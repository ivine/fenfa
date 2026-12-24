package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/openprx/fenfa/internal/clientauth"
	"github.com/openprx/fenfa/internal/config"
	"github.com/openprx/fenfa/internal/sourcecatalog"
	"github.com/openprx/fenfa/internal/store"
	"gorm.io/gorm"
)

type altStoreSource struct {
	Name        string        `json:"name"`
	Subtitle    string        `json:"subtitle"`
	Description string        `json:"description"`
	IconURL     string        `json:"iconURL,omitempty"`
	Website     string        `json:"website"`
	TintColor   string        `json:"tintColor"`
	Apps        []altStoreApp `json:"apps"`
	News        []any         `json:"news"`
}

type altStoreApp struct {
	Name                 string               `json:"name"`
	BundleIdentifier     string               `json:"bundleIdentifier"`
	DeveloperName        string               `json:"developerName"`
	Subtitle             string               `json:"subtitle"`
	LocalizedDescription string               `json:"localizedDescription"`
	IconURL              string               `json:"iconURL"`
	TintColor            string               `json:"tintColor"`
	Category             string               `json:"category"`
	Versions             []altStoreAppVersion `json:"versions"`
	AppPermissions       altStorePermissions  `json:"appPermissions"`
}

type altStoreAppVersion struct {
	Version              string `json:"version"`
	BuildVersion         string `json:"buildVersion"`
	BuildNumber          string `json:"buildNumber"`
	Date                 string `json:"date"`
	LocalizedDescription string `json:"localizedDescription,omitempty"`
	DownloadURL          string `json:"downloadURL"`
	Size                 int64  `json:"size"`
	MinOSVersion         string `json:"minOSVersion,omitempty"`
}

type altStorePermissions struct {
	Entitlements []string          `json:"entitlements"`
	Privacy      map[string]string `json:"privacy"`
}

func AltStoreSource(db *gorm.DB, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		var product *store.Product
		if c.Param("productID") != "" {
			item, err := findProductForRequest(db, c)
			if err != nil || !item.Published {
				c.JSON(http.StatusNotFound, gin.H{"ok": false, "error": gin.H{"code": "NOT_FOUND", "message": "product not found"}})
				return
			}
			product = &item
		}

		products, err := sourceProducts(db, product)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "error": gin.H{"code": "DATABASE_ERROR", "message": "failed to load source"}})
			return
		}
		var settings store.SystemSettings
		_ = db.Where("id = ?", "default").First(&settings).Error
		domains := resolvePublicDomains(c, db, cfg)
		token := c.Query("subscription_token")
		apps := make([]altStoreApp, 0)
		bundleIDs := make(map[string]bool)
		for _, item := range products {
			for _, app := range sourceProductApps(db, settings, item, domains, token) {
				if bundleIDs[app.BundleIdentifier] {
					continue
				}
				bundleIDs[app.BundleIdentifier] = true
				apps = append(apps, app)
			}
		}

		name := settings.Organization
		if name == "" {
			name = "Fenfa"
		}
		description := "Latest published iOS releases."
		iconURL := ""
		if product != nil {
			name = product.Name
			description = product.Description
			iconURL = sourceIconURL(*product, domains.Primary, token)
		} else if len(apps) > 0 {
			iconURL = apps[0].IconURL
		}
		website := domains.Primary + "/catalog"
		if product != nil {
			website = domains.Primary + "/products/" + url.PathEscape(productPathKey(*product))
		}
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.JSON(http.StatusOK, altStoreSource{
			Name: name, Subtitle: description, Description: description,
			IconURL: iconURL, Website: website, TintColor: "#46D7D4",
			Apps: apps, News: []any{},
		})
	}
}

func sourceProducts(db *gorm.DB, product *store.Product) ([]store.Product, error) {
	if product != nil {
		return []store.Product{*product}, nil
	}
	var products []store.Product
	err := db.Where("published = ?", true).Order("name asc, id asc").Find(&products).Error
	return products, err
}

func sourceProductApps(db *gorm.DB, settings store.SystemSettings, product store.Product, domains publicDomains, token string) []altStoreApp {
	var variants []store.Variant
	if err := db.Where("product_id = ? AND platform = ? AND published = ?", product.ID, "ios", true).
		Order("sort_order asc, created_at asc, id asc").Find(&variants).Error; err != nil {
		return []altStoreApp{}
	}
	apps := make([]altStoreApp, 0, len(variants))
	for _, variant := range variants {
		release, ok := sourcecatalog.LatestRelease(db, settings, variant)
		if !ok {
			continue
		}
		bundleID := sourcecatalog.BundleIdentifier(db, variant, release)
		if bundleID == "" {
			continue
		}
		name := variant.DisplayName
		if name == "" {
			name = product.Name
		}
		minOS := release.MinOS
		if minOS == "" {
			minOS = variant.MinOS
		}
		iconURL := sourceIconURL(product, domains.Primary, token)
		subtitle, localizedDescription, versionDescription := sourceAppText(product.Description, release)
		buildNumber := strconv.FormatInt(release.Build, 10)
		apps = append(apps, altStoreApp{
			Name: name, BundleIdentifier: bundleID, DeveloperName: settings.Organization,
			Subtitle: subtitle, LocalizedDescription: localizedDescription,
			IconURL: iconURL, TintColor: "#46D7D4", Category: "other",
			Versions: []altStoreAppVersion{{
				Version: release.Version, BuildVersion: buildNumber, BuildNumber: buildNumber,
				Date: release.CreatedAt.UTC().Format(time.RFC3339), LocalizedDescription: versionDescription,
				DownloadURL: clientauth.WithSubscriptionToken(domains.DownloadBase+"/d/"+release.ID, token),
				Size:        release.SizeBytes, MinOSVersion: minOS,
			}},
			AppPermissions: altStorePermissions{Entitlements: []string{}, Privacy: map[string]string{}},
		})
	}
	return apps
}

func sourceAppText(productDescription string, release store.Release) (string, string, string) {
	var summary string
	for _, line := range strings.Split(release.Changelog, "\n") {
		if summary = strings.TrimSpace(line); summary != "" {
			break
		}
	}
	if summary == "" {
		return productDescription, productDescription, productDescription
	}
	subtitle := "Build " + strconv.FormatInt(release.Build, 10) + " · " + summary
	localizedDescription := "最新更新：\n" + release.Changelog
	if productDescription != "" {
		localizedDescription = productDescription + "\n\n" + localizedDescription
	}
	return subtitle, localizedDescription, release.Changelog
}

func sourceIconURL(product store.Product, primary, token string) string {
	return clientauth.WithSubscriptionToken(productIconURL(product, primary), token)
}

func IssueSubscription(access *clientauth.Access, db *gorm.DB, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.ContentType() != "application/json" {
			c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": gin.H{"code": "BAD_REQUEST", "message": "expected a JSON request"}})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		var request any
		decoder := json.NewDecoder(c.Request.Body)
		if err := decoder.Decode(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": gin.H{"code": "BAD_REQUEST", "message": "expected a JSON request"}})
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": gin.H{"code": "BAD_REQUEST", "message": "expected one JSON value"}})
			return
		}

		resourceID := ""
		sourcePath := "/source.json"
		if c.Param("productID") != "" {
			product, err := findProductForRequest(db, c)
			if err != nil || !product.Published {
				c.JSON(http.StatusNotFound, gin.H{"ok": false, "error": gin.H{"code": "NOT_FOUND", "message": "product not found"}})
				return
			}
			resourceID = product.ID
			sourcePath = "/products/" + url.PathEscape(productPathKey(product)) + "/source.json"
		}
		token, err := access.Issue(clientauth.SubscriptionScope, resourceID, clientauth.SubscriptionLifetime)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "error": gin.H{"code": "ACCESS_ERROR", "message": "failed to create subscription"}})
			return
		}
		domains := resolvePublicDomains(c, db, cfg)
		expiresAt := time.Now().Add(clientauth.SubscriptionLifetime)
		c.JSON(http.StatusOK, gin.H{"ok": true, "data": gin.H{
			"token": token, "source_url": clientauth.WithSubscriptionToken(domains.Primary+sourcePath, token),
			"expires_at": expiresAt.UTC().Format(time.RFC3339),
		}})
	}
}

func ResetSubscriptions(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.ContentType() != "application/json" {
			c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": gin.H{"code": "BAD_REQUEST", "message": "expected a JSON request"}})
			return
		}
		result := db.Where("scope = ?", clientauth.SubscriptionScope).Delete(&store.ClientAccessToken{})
		if result.Error != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "error": gin.H{"code": "DATABASE_ERROR", "message": "failed to reset subscriptions"}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "data": gin.H{"revoked": result.RowsAffected}})
	}
}
