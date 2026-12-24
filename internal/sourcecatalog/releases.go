package sourcecatalog

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/openprx/fenfa/internal/store"
	"gorm.io/gorm"
)

func ReleaseDownloadable(settings store.SystemSettings, release store.Release) bool {
	if release.StoragePath == "" {
		return false
	}
	ext := release.FileExt
	if ext == "" {
		ext = strings.TrimPrefix(filepath.Ext(strings.TrimSpace(release.StoragePath)), ".")
	}
	if !strings.EqualFold(strings.TrimPrefix(ext, "."), "ipa") {
		return false
	}
	if strings.HasPrefix(release.StoragePath, "s3://") {
		return settings.S3PublicURL != ""
	}
	info, err := os.Stat(release.StoragePath)
	return err == nil && info.Mode().IsRegular()
}

func LatestRelease(db *gorm.DB, settings store.SystemSettings, variant store.Variant) (store.Release, bool) {
	var releases []store.Release
	if err := db.Where("variant_id = ?", variant.ID).Order("created_at desc, id desc").Find(&releases).Error; err != nil {
		return store.Release{}, false
	}
	for _, release := range releases {
		if ReleaseDownloadable(settings, release) {
			return release, true
		}
	}
	return store.Release{}, false
}

func BundleIdentifier(db *gorm.DB, variant store.Variant, release store.Release) string {
	if variant.Identifier != "" {
		return variant.Identifier
	}
	var profile store.ProvisioningProfile
	if err := db.Where("release_id = ?", release.ID).First(&profile).Error; err == nil {
		return profile.BundleID
	}
	return ""
}

func ReleaseProductID(db *gorm.DB, releaseID string) string {
	var release store.Release
	if err := db.Where("id = ?", releaseID).First(&release).Error; err != nil {
		return ""
	}
	var variant store.Variant
	if err := db.Where("id = ? AND platform = ? AND published = ?", release.VariantID, "ios", true).First(&variant).Error; err != nil {
		return ""
	}
	var product store.Product
	if err := db.Select("id").Where("id = ? AND published = ?", variant.ProductID, true).First(&product).Error; err != nil {
		return ""
	}
	var settings store.SystemSettings
	if err := db.Where("id = ?", "default").First(&settings).Error; err != nil {
		return ""
	}
	latest, ok := LatestRelease(db, settings, variant)
	if !ok || latest.ID != release.ID || BundleIdentifier(db, variant, release) == "" {
		return ""
	}
	return product.ID
}
