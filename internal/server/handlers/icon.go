package handlers

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/openprx/fenfa/internal/store"
)

const defaultIconSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128"><rect width="128" height="128" rx="28" fill="#46d7d4"/><path d="M34 28h64v18H54v16h36v18H54v20H34z" fill="#102c2b"/></svg>`

func DefaultIcon(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=86400")
	c.Data(http.StatusOK, "image/svg+xml", []byte(defaultIconSVG))
}

// AppIcon serves the app icon as PNG under /icon/:appID.png
func AppIcon(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		appID := c.Param("appID")
		var app store.App
		if err := db.Where("id = ?", appID).First(&app).Error; err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		serveIconPath(c, resolveStoredIconPath(app.IconPath, filepath.ToSlash(filepath.Join("uploads", app.ID, "icon.png"))))
	}
}

// ProductIcon serves the product icon under /icon/products/:productID.
func ProductIcon(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		productID := c.Param("productID")
		var product store.Product
		if err := db.Where("id = ?", productID).First(&product).Error; err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		serveIconPath(c, resolveStoredIconPath(product.IconPath, filepath.ToSlash(filepath.Join("uploads", product.ID, "icon.png"))))
	}
}

func resolveStoredIconPath(storedPath, fallbackPath string) string {
	if storedPath != "" {
		return storedPath
	}
	return fallbackPath
}

func serveIconPath(c *gin.Context, iconPath string) {
	if _, err := os.Stat(iconPath); err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	b, err := os.ReadFile(iconPath)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	ct := http.DetectContentType(b)
	if ct == "application/octet-stream" {
		ct = "image/png"
	}
	c.Data(http.StatusOK, ct, b)
}
