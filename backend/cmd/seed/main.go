package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"log"
	"os"
	"path/filepath"

	"github.com/ussg43/listings/backend/internal/db"
	"golang.org/x/crypto/bcrypt"
)

type seedUser struct {
	id    string
	email string
}

type seedListing struct {
	id          string
	userID      string
	title       string
	description string
	listingType string
	condition   string
	status      string
	photo       string
}

var seedUsers = []seedUser{
	{id: "seed-user-alex", email: "alex@example.test"},
	{id: "seed-user-jamie", email: "jamie@example.test"},
	{id: "seed-user-taylor", email: "taylor@example.test"},
}

var seedListings = []seedListing{
	{
		id: "seed-listing-movie-poster", userID: "seed-user-jamie",
		title: "Back to the Future Poster", description: "Movie poster in good condition.",
		listingType: "trade", condition: "great", status: "available", photo: "backtothefuture_poster.jpg",
	},
	{
		id: "seed-listing-hoodie", userID: "seed-user-taylor",
		title: "Balenciaga Hoodie", description: "Warm hoodie, gently used.",
		listingType: "sale", condition: "good", status: "pending", photo: "balenciaga_hoodie.jpg",
	},
	{
		id: "seed-listing-shorts", userID: "seed-user-alex",
		title: "Basketball Shorts", description: "Comfortable shorts for the court.",
		listingType: "giveaway", condition: "fair", status: "available", photo: "basketball_shorts.jpg",
	},
	{
		id: "seed-listing-beanbag", userID: "seed-user-jamie",
		title: "Beanbag Chair", description: "A cozy chair for a bedroom or game room.",
		listingType: "sale", condition: "great", status: "available", photo: "beanbag_chair.jpg",
	},
	{
		id: "seed-listing-desk-lamp", userID: "seed-user-taylor",
		title: "Desk Lamp", description: "A practical lamp for a study desk.",
		listingType: "trade", condition: "good", status: "sold", photo: "desk_lamo.jpg",
	},
	{
		id: "seed-listing-sneakers", userID: "seed-user-alex",
		title: "Nike Shoes", description: "Everyday sneakers, still in wearable condition.",
		listingType: "sale", condition: "fair", status: "available", photo: "nikeshoes.jpg",
	},
	{
		id: "seed-listing-jersey", userID: "seed-user-jamie",
		title: "Real Madrid Jersey", description: "Football jersey in great condition.",
		listingType: "giveaway", condition: "great", status: "available", photo: "real_madrid_jersey.jpg",
	},
	{
		id: "seed-listing-swift-shirt", userID: "seed-user-taylor",
		title: "Taylor Swift T-shirt", description: "Concert T-shirt, gently worn.",
		listingType: "sale", condition: "good", status: "available", photo: "tswift_tshirt.jpg",
	},
}

func main() {
	if err := run(); err != nil {
		log.Printf("seed database: %v", err)
		os.Exit(1)
	}
}

func run() error {
	database, err := db.New()
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer database.Close()

	photoDir := os.Getenv("PHOTO_DIR")
	if photoDir == "" {
		photoDir = filepath.Join("data", "photos")
	}
	if err := stagePhotos(filepath.Join("assets"), photoDir); err != nil {
		return err
	}

	ctx := context.Background()
	tx, err := database.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("testing123"), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash test password: %w", err)
	}
	for _, user := range seedUsers {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO users (id, email, password_hash)
			VALUES ($1, $2, $3)
			ON CONFLICT (id) DO NOTHING`,
			user.id, user.email, passwordHash,
		)
		if err != nil {
			return fmt.Errorf("insert user %s: %w", user.email, err)
		}
	}

	for _, listing := range seedListings {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO listings (id, user_id, title, description, listing_type, condition, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (id) DO NOTHING`,
			listing.id, listing.userID, listing.title, listing.description,
			listing.listingType, listing.condition, listing.status,
		)
		if err != nil {
			return fmt.Errorf("insert listing %s: %w", listing.id, err)
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO listing_photos (listing_id, position, filename)
			VALUES ($1, 0, $2)
			ON CONFLICT (listing_id, position) DO NOTHING`,
			listing.id, seededPhotoName(listing.photo),
		)
		if err != nil {
			return fmt.Errorf("insert photo for listing %s: %w", listing.id, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit seed data: %w", err)
	}
	log.Printf("seeded %d users and %d listings", len(seedUsers), len(seedListings))
	return nil
}

func stagePhotos(assetsDir, photoDir string) error {
	if err := os.MkdirAll(photoDir, 0o750); err != nil {
		return fmt.Errorf("create photo directory: %w", err)
	}
	for _, listing := range seedListings {
		content, err := os.ReadFile(filepath.Join(assetsDir, listing.photo))
		if err != nil {
			return fmt.Errorf("read asset %s: %w", listing.photo, err)
		}
		_, format, err := image.DecodeConfig(bytes.NewReader(content))
		if err != nil || format != "jpeg" {
			return fmt.Errorf("asset %s is not a valid JPEG", listing.photo)
		}

		target := filepath.Join(photoDir, seededPhotoName(listing.photo))
		if existing, err := os.ReadFile(target); err == nil {
			if !bytes.Equal(existing, content) {
				return fmt.Errorf("photo file %s exists with different contents", target)
			}
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("read photo file %s: %w", target, err)
		}

		if err := writeNewPhoto(target, content); err != nil {
			return err
		}
	}
	return nil
}

func writeNewPhoto(path string, content []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return fmt.Errorf("create photo file %s: %w", path, err)
	}
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write photo file %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("close photo file %s: %w", path, err)
	}
	return nil
}

func seededPhotoName(asset string) string {
	return "seed-" + filepath.Base(asset)
}
