package store

import "gorm.io/gorm"

func FindProductByIDOrSlug(db *gorm.DB, key string) (Product, error) {
	var product Product
	if key == "" {
		return product, gorm.ErrRecordNotFound
	}
	if err := db.Where("id = ?", key).First(&product).Error; err == nil {
		return product, nil
	}
	if err := db.Where("slug = ?", key).First(&product).Error; err == nil {
		return product, nil
	}
	return Product{}, gorm.ErrRecordNotFound
}
