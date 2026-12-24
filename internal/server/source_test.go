package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/openprx/fenfa/internal/clientauth"
	"github.com/openprx/fenfa/internal/store"
)

type testAltStoreSource struct {
	Name    string `json:"name"`
	IconURL string `json:"iconURL"`
	Apps    []struct {
		Name                 string `json:"name"`
		BundleIdentifier     string `json:"bundleIdentifier"`
		Subtitle             string `json:"subtitle"`
		LocalizedDescription string `json:"localizedDescription"`
		IconURL              string `json:"iconURL"`
		Versions             []struct {
			Version              string `json:"version"`
			BuildVersion         string `json:"buildVersion"`
			BuildNumber          string `json:"buildNumber"`
			Date                 string `json:"date"`
			LocalizedDescription string `json:"localizedDescription"`
			DownloadURL          string `json:"downloadURL"`
		} `json:"versions"`
	} `json:"apps"`
	News []any `json:"news"`
}

func decodeAltStoreSource(t *testing.T, body []byte) testAltStoreSource {
	t.Helper()
	var source testAltStoreSource
	if err := json.Unmarshal(body, &source); err != nil {
		t.Fatal(err)
	}
	return source
}

func TestAltStoreSourcesOnlyContainLatestDownloadablePublishedIOSReleases(t *testing.T) {
	g, db, _ := clientTestSetup(t, "")
	latestPath := filepath.Join(t.TempDir(), "latest.ipa")
	if err := os.WriteFile(latestPath, []byte("latest ipa"), 0600); err != nil {
		t.Fatal(err)
	}
	latest := store.Release{ID: "rel_ios_latest", VariantID: "var_ios", Version: "2.0", Build: 20, FileExt: "ipa", StoragePath: latestPath, CreatedAt: time.Now().Add(time.Hour)}
	if err := db.Create(&latest).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&store.Release{}).Where("id = ?", "rel_ios").Update("created_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&store.Variant{}).Where("id = ?", "var_windows").Update("published", false).Error; err != nil {
		t.Fatal(err)
	}
	missing := store.Variant{ID: "var_ios_missing", ProductID: "prd_client", Platform: "ios", Identifier: "com.example.missing", Published: true}
	if err := db.Create(&missing).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&store.Release{ID: "rel_missing", VariantID: missing.ID, Version: "3.0", FileExt: ".ipa", StoragePath: filepath.Join(t.TempDir(), "missing.ipa")}).Error; err != nil {
		t.Fatal(err)
	}
	hidden := store.Product{ID: "prd_hidden", Slug: "hidden", Name: "Hidden", Published: false}
	if err := db.Create(&hidden).Error; err != nil {
		t.Fatal(err)
	}
	hiddenVariant := store.Variant{ID: "var_hidden", ProductID: hidden.ID, Platform: "ios", Identifier: "com.example.hidden", Published: true}
	if err := db.Create(&hiddenVariant).Error; err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/source.json", "/products/client-product/source.json"} {
		w := clientRequest(g, http.MethodGet, path, "", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		source := decodeAltStoreSource(t, w.Body.Bytes())
		if len(source.Apps) != 1 || source.Apps[0].BundleIdentifier != "com.example.client" || len(source.Apps[0].Versions) != 1 {
			t.Fatalf("unexpected apps at %s: %+v", path, source.Apps)
		}
		version := source.Apps[0].Versions[0]
		if version.Version != "2.0" || version.BuildVersion != "20" || version.BuildNumber != "20" || version.DownloadURL != "https://downloads.example.com/d/rel_ios_latest" || version.Date == "" {
			t.Fatalf("unexpected version: %+v", version)
		}
		if source.News == nil {
			t.Fatal("news must be an empty array")
		}
		if source.IconURL != "https://downloads.example.com/icon/default.svg" {
			t.Fatalf("invalid default icon: %q", source.IconURL)
		}
		icon := clientRequest(g, http.MethodGet, source.IconURL, "", nil)
		if icon.Code != http.StatusOK || icon.Header().Get("Content-Type") != "image/svg+xml" {
			t.Fatalf("default icon unavailable: %d %s", icon.Code, icon.Header().Get("Content-Type"))
		}
	}
}

func TestAltStoreSourcesDescribeLatestBuildAndFallBackWithoutChangelog(t *testing.T) {
	g, db, _ := clientTestSetup(t, "test-client-password")
	cookie := clientLogin(t, g)
	const productDescription = "产品介绍"
	if err := db.Model(&store.Product{}).Where("id = ?", "prd_client").Update("description", productDescription).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&store.Release{}).Where("id = ?", "rel_ios").Update("created_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	latestPath := filepath.Join(t.TempDir(), "build-36.ipa")
	if err := os.WriteFile(latestPath, []byte("build 36"), 0600); err != nil {
		t.Fatal(err)
	}
	const changelog = "\n  优化压缩面板及撤销功能  \n保留第二行完整说明\n"
	latest := store.Release{
		ID: "rel_ios_build_36", VariantID: "var_ios", Version: "1.0", Build: 36,
		Changelog: changelog, FileExt: "ipa", StoragePath: latestPath,
		CreatedAt: time.Now().Add(time.Hour),
	}
	if err := db.Create(&latest).Error; err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name            string
		subscriptionAPI string
		sourcePath      string
	}{
		{name: "global", subscriptionAPI: "/api/client/subscription", sourcePath: "/source.json"},
		{name: "product", subscriptionAPI: "/api/products/client-product/subscription", sourcePath: "/products/client-product/source.json"},
	} {
		t.Run(test.name, func(t *testing.T) {
			token := issueTestSubscription(t, g, test.subscriptionAPI, cookie)
			sourceURL := test.sourcePath + "?subscription_token=" + url.QueryEscape(token)
			response := clientRequest(g, http.MethodGet, sourceURL, "", nil)
			if response.Code != http.StatusOK {
				t.Fatalf("source subscription rejected: %d %s", response.Code, response.Body.String())
			}
			source := decodeAltStoreSource(t, response.Body.Bytes())
			if len(source.Apps) != 1 || len(source.Apps[0].Versions) != 1 {
				t.Fatalf("unexpected source: %+v", source)
			}
			app := source.Apps[0]
			version := app.Versions[0]
			if version.Version != "1.0" || version.BuildVersion != "36" || version.BuildNumber != "36" {
				t.Fatalf("latest same-version build not selected: %+v", version)
			}
			if app.Subtitle != "Build 36 · 优化压缩面板及撤销功能" {
				t.Fatalf("unexpected subtitle: %q", app.Subtitle)
			}
			if want := productDescription + "\n\n最新更新：\n" + changelog; app.LocalizedDescription != want {
				t.Fatalf("unexpected app description: %q", app.LocalizedDescription)
			}
			if version.LocalizedDescription != changelog {
				t.Fatalf("version changelog was not preserved: %q", version.LocalizedDescription)
			}
			if parsed, err := url.Parse(version.DownloadURL); err != nil || parsed.Query().Get("subscription_token") != token {
				t.Fatalf("invalid subscription download URL: %s", version.DownloadURL)
			}
			if download := clientRequest(g, http.MethodGet, version.DownloadURL, "", nil); download.Code != http.StatusOK {
				t.Fatalf("subscription download rejected: %d %s", download.Code, download.Body.String())
			}
		})
	}

	if err := db.Model(&store.Release{}).Where("id = ?", latest.ID).Update("changelog", " \n\t\n ").Error; err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path            string
		subscriptionAPI string
	}{
		{path: "/source.json", subscriptionAPI: "/api/client/subscription"},
		{path: "/products/client-product/source.json", subscriptionAPI: "/api/products/client-product/subscription"},
	} {
		token := issueTestSubscription(t, g, test.subscriptionAPI, cookie)
		path := test.path + "?subscription_token=" + url.QueryEscape(token)
		response := clientRequest(g, http.MethodGet, path, "", nil)
		if response.Code != http.StatusOK {
			t.Fatalf("fallback source rejected at %s: %d %s", test.path, response.Code, response.Body.String())
		}
		source := decodeAltStoreSource(t, response.Body.Bytes())
		app := source.Apps[0]
		if app.Subtitle != productDescription || app.LocalizedDescription != productDescription || app.Versions[0].LocalizedDescription != productDescription {
			t.Fatalf("blank changelog did not fall back at %s: %+v", test.path, app)
		}
	}
}

func TestClientSubscriptionScopesCookielessResourcesAndAdminReset(t *testing.T) {
	g, db, _ := clientTestSetup(t, "test-client-password")
	cookie := clientLogin(t, g)
	iconPath := filepath.Join(t.TempDir(), "icon.png")
	if err := os.WriteFile(iconPath, []byte("not really a png"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&store.Product{}).Where("id = ?", "prd_client").Update("icon_path", iconPath).Error; err != nil {
		t.Fatal(err)
	}
	if w := clientRequest(g, http.MethodGet, "/source.json", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("source without token: %d", w.Code)
	}

	globalResponse := clientRequest(g, http.MethodPost, "/api/client/subscription", `{}`, cookie)
	if globalResponse.Code != http.StatusOK {
		t.Fatalf("issue global subscription: %d %s", globalResponse.Code, globalResponse.Body.String())
	}
	var issued struct {
		Data struct {
			Token     string `json:"token"`
			SourceURL string `json:"source_url"`
			ExpiresAt string `json:"expires_at"`
		} `json:"data"`
	}
	if err := json.Unmarshal(globalResponse.Body.Bytes(), &issued); err != nil {
		t.Fatal(err)
	}
	if issued.Data.Token == "" || issued.Data.ExpiresAt == "" {
		t.Fatalf("incomplete subscription: %+v", issued.Data)
	}
	sourceResponse := clientRequest(g, http.MethodGet, issued.Data.SourceURL, "", nil)
	if sourceResponse.Code != http.StatusOK {
		t.Fatalf("cookieless source: %d %s", sourceResponse.Code, sourceResponse.Body.String())
	}
	source := decodeAltStoreSource(t, sourceResponse.Body.Bytes())
	if len(source.Apps) != 1 {
		t.Fatalf("unexpected source: %+v", source)
	}
	for _, resourceURL := range []string{source.Apps[0].IconURL, source.Apps[0].Versions[0].DownloadURL} {
		parsed, err := url.Parse(resourceURL)
		if err != nil || parsed.Query().Get("subscription_token") != issued.Data.Token {
			t.Fatalf("resource does not carry subscription token: %s", resourceURL)
		}
		if w := clientRequest(g, http.MethodGet, resourceURL, "", nil); w.Code != http.StatusOK {
			t.Fatalf("cookieless resource %s: %d %s", resourceURL, w.Code, w.Body.String())
		}
	}

	other := store.Product{ID: "prd_other", Slug: "other", Name: "Other", Published: true}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	otherVariant := store.Variant{ID: "var_other", ProductID: other.ID, Platform: "ios", Identifier: "com.example.other", Published: true}
	if err := db.Create(&otherVariant).Error; err != nil {
		t.Fatal(err)
	}
	otherPath := filepath.Join(t.TempDir(), "other.ipa")
	if err := os.WriteFile(otherPath, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&store.Release{ID: "rel_other", VariantID: otherVariant.ID, Version: "1.0", FileExt: ".ipa", StoragePath: otherPath}).Error; err != nil {
		t.Fatal(err)
	}

	productResponse := clientRequest(g, http.MethodPost, "/api/products/client-product/subscription", `{}`, cookie)
	var productIssued struct {
		Data struct {
			Token     string `json:"token"`
			SourceURL string `json:"source_url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(productResponse.Body.Bytes(), &productIssued); err != nil {
		t.Fatal(err)
	}
	productToken := productIssued.Data.Token
	if w := clientRequest(g, http.MethodGet, productIssued.Data.SourceURL, "", nil); w.Code != http.StatusOK {
		t.Fatalf("product source: %d", w.Code)
	}
	if w := clientRequest(g, http.MethodGet, "/d/rel_ios?subscription_token="+productToken, "", nil); w.Code != http.StatusOK {
		t.Fatalf("product download: %d", w.Code)
	}
	for _, path := range []string{
		"/source.json?subscription_token=" + productToken,
		"/d/rel_other?subscription_token=" + productToken,
		"/ios/rel_ios/manifest.plist?subscription_token=" + productToken,
		"/api/products?subscription_token=" + productToken,
	} {
		w := clientRequest(g, http.MethodGet, path, "", nil)
		if path == "/d/rel_other?subscription_token="+productToken || path == "/ios/rel_ios/manifest.plist?subscription_token="+productToken {
			if w.Code != http.StatusSeeOther {
				t.Fatalf("product token escaped its resource scope at %s: %d", path, w.Code)
			}
		} else if w.Code != http.StatusUnauthorized {
			t.Fatalf("product token escaped its scope at %s: %d", path, w.Code)
		}
	}

	formRequest := httptest.NewRequest(http.MethodPost, "https://downloads.example.com/admin/api/client-subscription/reset", strings.NewReader("reset=1"))
	formRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	formResponse := httptest.NewRecorder()
	g.ServeHTTP(formResponse, formRequest)
	if formResponse.Code != http.StatusBadRequest {
		t.Fatalf("cross-site form reset accepted: %d", formResponse.Code)
	}
	if w := clientRequest(g, http.MethodGet, issued.Data.SourceURL, "", nil); w.Code != http.StatusOK {
		t.Fatalf("form reset revoked tokens: %d", w.Code)
	}

	reset := clientRequest(g, http.MethodPost, "/admin/api/client-subscription/reset", `{}`, nil)
	if reset.Code != http.StatusOK {
		t.Fatalf("reset subscriptions: %d %s", reset.Code, reset.Body.String())
	}
	if w := clientRequest(g, http.MethodGet, issued.Data.SourceURL, "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("global token survived reset: %d", w.Code)
	}
	if w := clientRequest(g, http.MethodGet, "/api/products", "", cookie); w.Code != http.StatusOK {
		t.Fatalf("reset revoked browser session: %d", w.Code)
	}

	fresh := clientRequest(g, http.MethodPost, "/api/client/subscription", `{}`, cookie)
	if err := json.Unmarshal(fresh.Body.Bytes(), &issued); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&store.ClientAccessToken{}).Where("scope = ?", clientauth.SubscriptionScope).Update("expires_at", time.Now().Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}
	if w := clientRequest(g, http.MethodGet, issued.Data.SourceURL, "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("expired subscription accepted: %d", w.Code)
	}
}

func issueTestSubscription(t *testing.T, g *gin.Engine, path string, cookie *http.Cookie) string {
	t.Helper()
	w := clientRequest(g, http.MethodPost, path, `{}`, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("issue subscription at %s: %d %s", path, w.Code, w.Body.String())
	}
	var response struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.Data.Token == "" {
		t.Fatalf("invalid subscription response: %s", w.Body.String())
	}
	return response.Data.Token
}

func TestClientSubscriptionDownloadsOnlyLatestPublishedSourceReleases(t *testing.T) {
	g, db, cfg := clientTestSetup(t, "test-client-password")
	cookie := clientLogin(t, g)
	token := issueTestSubscription(t, g, "/api/client/subscription", cookie)
	if err := db.Model(&store.Release{}).Where("id = ?", "rel_ios").Update("created_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}

	historicalPath := filepath.Join(t.TempDir(), "historical.ipa")
	if err := os.WriteFile(historicalPath, []byte("historical"), 0600); err != nil {
		t.Fatal(err)
	}
	historical := store.Release{ID: "rel_ios_historical", VariantID: "var_ios", Version: "0.9", FileExt: ".ipa", StoragePath: historicalPath, CreatedAt: time.Now().Add(-time.Hour)}
	if err := db.Create(&historical).Error; err != nil {
		t.Fatal(err)
	}
	noBundle := store.Variant{ID: "var_no_bundle", ProductID: "prd_client", Platform: "ios", Published: true}
	if err := db.Create(&noBundle).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&store.Release{ID: "rel_no_bundle", VariantID: noBundle.ID, Version: "1.0", FileExt: ".ipa", StoragePath: historicalPath}).Error; err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "archive.zip")
	if err := os.WriteFile(zipPath, []byte("zip"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&store.Release{ID: "rel_ios_zip", VariantID: "var_ios", Version: "3.0", FileExt: ".zip", StoragePath: zipPath, CreatedAt: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}

	if w := clientRequest(g, http.MethodGet, "/d/rel_ios?subscription_token="+token, "", nil); w.Code != http.StatusOK {
		t.Fatalf("latest source release rejected: %d", w.Code)
	}
	for _, releaseID := range []string{"rel_ios_historical", "rel_windows", "rel_no_bundle", "rel_ios_zip"} {
		if w := clientRequest(g, http.MethodGet, "/d/"+releaseID+"?subscription_token="+token, "", nil); w.Code != http.StatusSeeOther {
			t.Fatalf("subscription downloaded release outside source %s: %d", releaseID, w.Code)
		}
	}
	for _, releaseID := range []string{"rel_ios_historical", "rel_windows"} {
		if w := clientRequest(g, http.MethodGet, "/d/"+releaseID, "", cookie); w.Code != http.StatusOK {
			t.Fatalf("session download behavior changed for %s: %d", releaseID, w.Code)
		}
		grant, err := clientauth.New(db, cfg.Auth.ClientPassword).Issue(clientauth.DownloadScope, releaseID, clientauth.DownloadLifetime)
		if err != nil {
			t.Fatal(err)
		}
		if w := clientRequest(g, http.MethodGet, "/d/"+releaseID+"?access_token="+grant, "", nil); w.Code != http.StatusOK {
			t.Fatalf("download grant behavior changed for %s: %d", releaseID, w.Code)
		}
	}

	for _, update := range []struct {
		model any
		where string
		id    string
	}{
		{&store.Variant{}, "id = ?", "var_ios"},
		{&store.Product{}, "id = ?", "prd_client"},
	} {
		if err := db.Model(update.model).Where(update.where, update.id).Update("published", false).Error; err != nil {
			t.Fatal(err)
		}
		if w := clientRequest(g, http.MethodGet, "/d/rel_ios?subscription_token="+token, "", nil); w.Code != http.StatusSeeOther {
			t.Fatalf("unpublished source release accepted: %d", w.Code)
		}
		if err := db.Model(update.model).Where(update.where, update.id).Update("published", true).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&store.Release{}).Where("id = ?", "rel_ios").Update("storage_path", filepath.Join(t.TempDir(), "missing.ipa")).Error; err != nil {
		t.Fatal(err)
	}
	if w := clientRequest(g, http.MethodGet, "/d/rel_ios?subscription_token="+token, "", nil); w.Code != http.StatusSeeOther {
		t.Fatalf("unavailable source release accepted: %d", w.Code)
	}
}

func TestProductSourceAuthenticationUsesIDBeforeSlug(t *testing.T) {
	g, db, _ := clientTestSetup(t, "test-client-password")
	cookie := clientLogin(t, g)
	products := []store.Product{
		{ID: "shared-product", Slug: "id-product", Name: "ID product", Published: true},
		{ID: "slug-product", Slug: "shared-product", Name: "Slug product", Published: true},
	}
	artifactPath := filepath.Join(t.TempDir(), "collision.ipa")
	if err := os.WriteFile(artifactPath, []byte("artifact"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, product := range products {
		if err := db.Create(&product).Error; err != nil {
			t.Fatal(err)
		}
		variant := store.Variant{ID: "var_" + product.ID, ProductID: product.ID, Platform: "ios", Identifier: "com.example." + product.ID, Published: true}
		if err := db.Create(&variant).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&store.Release{ID: "rel_" + product.ID, VariantID: variant.ID, Version: "1.0", FileExt: ".ipa", StoragePath: artifactPath}).Error; err != nil {
			t.Fatal(err)
		}
	}

	idToken := issueTestSubscription(t, g, "/api/products/shared-product/subscription", cookie)
	slugToken := issueTestSubscription(t, g, "/api/products/slug-product/subscription", cookie)
	path := "/products/shared-product/source.json?subscription_token="
	w := clientRequest(g, http.MethodGet, path+idToken, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("ID product source rejected: %d %s", w.Code, w.Body.String())
	}
	source := decodeAltStoreSource(t, w.Body.Bytes())
	if len(source.Apps) != 1 || source.Apps[0].BundleIdentifier != "com.example.shared-product" {
		t.Fatalf("authentication and source selected different products: %+v", source.Apps)
	}
	if w := clientRequest(g, http.MethodGet, path+slugToken, "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("slug product token authenticated ID product: %d", w.Code)
	}
}
