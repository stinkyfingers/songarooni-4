package data

import (
	"fmt"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"songarooni/config"
	"strings"
	"time"
)

type Data struct {
	Dir                  string
	SlideIntervalSeconds time.Duration
	Features             []Feature
}

type Feature struct {
	Name             string        `json:"name"`
	Dir              string        `json:"dir"`
	Title            string        `json:"title"`
	FeatureItems     []FeatureItem `json:"feature_data,omitempty"`
	FeatureItemIndex int           `json:"-"`
}

type FeatureItem struct {
	Path   string        `json:"path"`
	Length time.Duration `json:"length"`
}

var supportedImageExts = map[string]string{
	".png": "image", ".jpg": "image", ".jpeg": "image", ".gif": "image", ".mp4": "video", ".mov": "video",
}

func NewData(cfg config.Config) *Data {
	return &Data{
		Features:             []Feature{},
		Dir:                  cfg.MediaDir,
		SlideIntervalSeconds: cfg.SlideIntervalSeconds,
	}
}

// func LoadJSON(filename, dataDir string, defaultLength time.Duration, cameraNames []string) (*Data, error) {
func LoadData(cfg config.Config) (*Data, error) {
	data := NewData(cfg)
	entries, err := os.ReadDir(cfg.MediaDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		data.Features = append(data.Features, Feature{
			Dir:  entry.Name(),
			Name: entry.Name(),
		})
	}

	err = data.PurgeCategory(cfg.MediaDir, "candids")
	if err != nil {
		return nil, err
	}
	cameraNames := cfg.CameraNames()
	liveVideoFeature := &Feature{
		Name:         "live_video",
		Dir:          "live_video",
		FeatureItems: []FeatureItem{},
	}
	for _, name := range cameraNames {
		liveVideoFeature.FeatureItems = append(liveVideoFeature.FeatureItems, FeatureItem{
			Path:   "live_video:" + name,
			Length: cfg.LiveVideoIntervalSeconds,
		})
	}
	data.Features = append(data.Features, *liveVideoFeature)
	return data, nil
}

func (d *Data) PurgeCategory(dataDir, dir string) error {
	path := filepath.Join(dataDir, dir)
	entries, err := os.ReadDir(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		err = os.Remove(filepath.Join(path, entry.Name()))
		if err != nil {
			return err
		}
	}

	return nil
}

func (d *Data) GetFeatures(channel *config.Channel) ([]Feature, error) {
	var features []Feature
	for _, channelDataName := range channel.Data {
		channelData, err := d.FindFeature(channelDataName)
		if err != nil {
			log.Println("error getting data for feature", channelDataName)
			continue
		}
		err = channelData.GetFeatureItems(d.Dir, d.SlideIntervalSeconds)
		if err != nil {
			return nil, err
		}
		features = append(features, *channelData)
	}
	return features, nil
}

func (d *Data) FindFeature(name string) (*Feature, error) {
	for _, feature := range d.Features {
		if feature.Name == name {
			return &feature, nil
		}
	}
	return nil, fmt.Errorf("feature not found")
}

func (f *Feature) GetFeatureItems(mediaDir string, defaultLength time.Duration) error {
	if f.Name == "live_video" {
		return nil // live_video category is synthetic, not a real directory of slides
	}
	dir := filepath.Join(mediaDir, f.Dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		filename := entry.Name()
		if strings.HasPrefix(filename, ".") {
			continue // skip hidden files
		}
		if entry.IsDir() {
			continue // skip subdirectories
		}
		path := filepath.Join(mediaDir, f.Dir, filename)
		length := defaultLength
		if ext, ok := supportedImageExts[filepath.Ext(path)]; ok && ext == "video" {
			length, err = MP4Duration(path)
			if err != nil {
				return fmt.Errorf("slide validation: error reading video duration for %s", path)
			}
		}
		featureItemPath, err := filepath.Rel(mediaDir, path)
		if err != nil {
			return err
		}
		f.FeatureItems = append(f.FeatureItems, FeatureItem{Path: featureItemPath, Length: length})
	}
	rand.Shuffle(len(f.FeatureItems), func(i, j int) {
		f.FeatureItems[i], f.FeatureItems[j] = f.FeatureItems[j], f.FeatureItems[i]
	})
	return nil
}

func (f *FeatureItem) IsVideo() bool {
	if ext, ok := supportedImageExts[filepath.Ext(f.Path)]; ok && ext == "video" {
		return true
	}
	return false
}

func (f *Feature) AdvanceFeatureItemIndex() {
	f.FeatureItemIndex = (f.FeatureItemIndex + 1) % len(f.FeatureItems)
}

func (f *Feature) NoAdvance() bool {
	return strings.HasPrefix(f.Name, "stop")
}
