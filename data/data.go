package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"songarooni/config"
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
	HoldDuration     time.Duration `json:"hold_duration"` // only used for live_video category
	FeatureItems     []FeatureItem `json:"feature_data,omitempty"`
	featureItemIndex *int          `json:"-"`
}

type FeatureItem struct {
	Path   string        `json:"path"`
	Length time.Duration `json:"length"`
}

var supportedImageExts = map[string]string{
	".png": "image", ".jpg": "image", ".jpeg": "image", ".gif": "image", ".mp4": "video",
}

func NewData() *Data {
	return &Data{
		Features: []Feature{},
	}
}

// func LoadJSON(filename, dataDir string, defaultLength time.Duration, cameraNames []string) (*Data, error) {
func LoadJSON(cfg config.Config) (*Data, error) {
	file, err := os.Open(cfg.DataFile)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data := NewData()
	err = json.NewDecoder(file).Decode(&data.Features)
	if err != nil {
		return nil, err
	}

	err = data.PurgeCategory(cfg.MediaDir, "candid")
	if err != nil {
		return nil, err
	}
	data.Dir = cfg.MediaDir
	data.SlideIntervalSeconds = cfg.SlideIntervalSeconds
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

func (d *Data) GetFeature(name string) (*Feature, error) {
	for _, feature := range d.Features {
		if feature.Name == name {
			err := feature.GetFeatureItems(d.Dir, d.SlideIntervalSeconds)
			fmt.Println("E", err)
			if err != nil {
				return nil, err
			}
			return &feature, nil
		}
	}
	return nil, fmt.Errorf("feature not found")
}

func (f *Feature) GetFeatureItems(mediaDir string, defaultLength time.Duration) error {
	dir := filepath.Join(mediaDir, f.Dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(mediaDir, f.Dir, entry.Name())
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
	return nil
}

// func (m *Mode) GetFeatureItems(f *Feature, cfg config.Config) ([]FeatureItem, error) {
// 	switch *m {
// 	case "live_video":
// 		liveVideoMode := LiveVideoMode(*m)
// 		return liveVideoMode.GetFeatureItems(f, cfg)
// 	case "all_videos":
// 		allVideosMode := AllVideosMode(*m)
// 		return allVideosMode.GetFeatureItems(f, cfg)
// 	default:
// 		defaultMode := DefaultMode(*m)
// 		return defaultMode.GetFeatureItems(f, cfg)
// 	}
// }

// func (a *AllVideosMode) GetFeatureItems(f *Feature, cfg config.Config) ([]FeatureItem, error) {
// 	var featureItems []FeatureItem
// 	err := filepath.WalkDir(f.Path, func(path string, d fs.DirEntry, err error) error {
// 		if err != nil {
// 			return err
// 		}
// 		if d.IsDir() {
// 			if strings.HasPrefix(d.Name(), ".") {
// 				return filepath.SkipDir
// 			}
// 		} else {
// 			if ext, ok := supportedImageExts[filepath.Ext(path)]; ok && ext == "video" {
// 				length, err := MP4Duration(path)
// 				if err != nil {
// 					return fmt.Errorf("slide validation: error reading video duration for %s", path)
// 				}
// 				featureItemPath, err := filepath.Rel(cfg.MediaDir, path)
// 				if err != nil {
// 					return err
// 				}
// 				featureItems = append(featureItems, FeatureItem{Path: featureItemPath, Length: length})
// 			}
// 		}
// 		return nil
// 	})
// 	if err != nil {
// 		return nil, err
// 	}
// 	rand.Shuffle(len(featureItems), func(i, j int) {
// 		featureItems[i], featureItems[j] = featureItems[j], featureItems[i]
// 	})
// 	return featureItems, nil
// }

// func (l *LiveVideoMode) GetFeatureItems(f *Feature, cfg config.Config) ([]FeatureItem, error) {
// 	cameraNames := cfg.CameraNames()
// 	var featureItems []FeatureItem
// 	for _, name := range cameraNames {
// 		featureItems = append(featureItems, FeatureItem{
// 			Path:   "live_video:" + name,
// 			Length: f.HoldDuration,
// 		})
// 	}
// 	return featureItems, nil
// }

// func (d *DefaultMode) GetFeatureItems(f *Feature, cfg config.Config) ([]FeatureItem, error) {
// 	// general slideshow stuff
// 	if f.Path == "" {
// 		return nil, nil
// 	}
// 	info, err := os.Stat(f.Path)
// 	if err != nil {
// 		// A structural category (logo/commercials/candid/...) tolerates its
// 		// directory not existing at all exactly like it tolerates an empty
// 		// one below — both just mean "nothing to show yet," not an error.
// 		// A plain song's directory missing entirely is a real problem
// 		// (LoadJSON drops the row), so only categorized rows get this pass.
// 		if os.IsNotExist(err) && f.Category != "" {
// 			log.Printf("category directory not found: %s: %s\n", f.Category, f.Path)
// 			return nil, nil
// 		}
// 		return nil, fmt.Errorf("slide directory not found: %s: %w", f.Path, err)
// 	}
// 	if !info.IsDir() {
// 		return nil, fmt.Errorf("not a directory: %s", f.Path)
// 	}

// 	entries, err := os.ReadDir(f.Path)
// 	if err != nil {
// 		return nil, fmt.Errorf("reading slide directory %s: %w", f.Path, err)
// 	}

// 	var featureItems []FeatureItem
// 	for _, e := range entries {
// 		if e.IsDir() {
// 			continue
// 		}
// 		// Skip dotfiles
// 		if strings.HasPrefix(e.Name(), ".") {
// 			continue
// 		}
// 		if typ, ok := supportedImageExts[strings.ToLower(filepath.Ext(e.Name()))]; ok {
// 			length := cfg.SlideIntervalSeconds
// 			if typ == "video" {
// 				length, err = MP4Duration(filepath.Join(f.Path, e.Name()))
// 				if err != nil {
// 					log.Println("slide validation: error reading video duration for", e.Name(), ":", err)
// 				}
// 			}
// 			featureItems = append(featureItems, FeatureItem{
// 				Path:   filepath.Join(f.Dir, e.Name()), // relative to slideDir, not absolute
// 				Length: length,
// 			})
// 		}
// 	}
// 	if len(featureItems) == 0 {
// 		if f.Category == "" {
// 			return nil, fmt.Errorf("no supported image files (.png, .jpg, .jpeg, .gif) in %s", f.Path)
// 		} else {
// 			log.Printf("empty category: %s\n", f.Category)
// 		}
// 	}
// 	rand.Shuffle(len(featureItems), func(i, j int) {
// 		featureItems[i], featureItems[j] = featureItems[j], featureItems[i]
// 	})
// 	return featureItems, nil
// }

// // func (f *Feature) GetFeatureItems(defaultLength time.Duration, cameraNames []string) error {
// // 	if f.Mode != nil {
// // 		featureItems, err := f.Mode.GetFeatureItems()
// // 		if err != nil {
// // 			return err
// // 		}
// // 		f.FeatureItems = featureItems
// // 		return nil
// // 	}

// // 	// live_video category: one synthetic FeatureItem per configured camera,
// // 	// sentinel-pathed "live_video:<name>" (see show/display.go's
// // 	// liveVideoPathPrefix and show/web/app.js's LIVE_VIDEO_PATH_PREFIX,
// // 	// which both parse that same convention). The existing round-robin
// // 	// index (IncrementFeatureItemIndex, used by cycle() for every category)
// // 	// cycles through this list one camera at a time across repeated
// // 	// appearances — no new cycling logic needed here.
// // 	if f.Category == "live_video" {
// // 		for _, name := range cameraNames {
// // 			f.FeatureItems = append(f.FeatureItems, FeatureItem{
// // 				Path:   "live_video:" + name,
// // 				Length: f.HoldDuration,
// // 			})
// // 		}
// // 		return nil
// // 	}
// // 	// general slideshow stuff
// // 	if f.Path == "" {
// // 		return nil
// // 	}
// // 	info, err := os.Stat(f.Path)
// // 	if err != nil {
// // 		// A structural category (logo/commercials/candid/...) tolerates its
// // 		// directory not existing at all exactly like it tolerates an empty
// // 		// one below — both just mean "nothing to show yet," not an error.
// // 		// A plain song's directory missing entirely is a real problem
// // 		// (LoadJSON drops the row), so only categorized rows get this pass.
// // 		if os.IsNotExist(err) && f.Category != "" {
// // 			log.Printf("category directory not found: %s: %s\n", f.Category, f.Path)
// // 			return nil
// // 		}
// // 		return fmt.Errorf("slide directory not found: %s: %w", f.Path, err)
// // 	}
// // 	if !info.IsDir() {
// // 		return fmt.Errorf("not a directory: %s", f.Path)
// // 	}

// // 	entries, err := os.ReadDir(f.Path)
// // 	if err != nil {
// // 		return fmt.Errorf("reading slide directory %s: %w", f.Path, err)
// // 	}

// // 	var featureItems []FeatureItem
// // 	for _, e := range entries {
// // 		if e.IsDir() {
// // 			continue
// // 		}
// // 		// Skip dotfiles
// // 		if strings.HasPrefix(e.Name(), ".") {
// // 			continue
// // 		}
// // 		if typ, ok := supportedImageExts[strings.ToLower(filepath.Ext(e.Name()))]; ok {
// // 			length := defaultLength
// // 			if typ == "video" {
// // 				length, err = MP4Duration(filepath.Join(f.Path, e.Name()))
// // 				if err != nil {
// // 					log.Println("slide validation: error reading video duration for", e.Name(), ":", err)
// // 				}
// // 			}
// // 			featureItems = append(featureItems, FeatureItem{
// // 				Path:   filepath.Join(f.Dir, e.Name()), // relative to slideDir, not absolute
// // 				Length: length,
// // 			})
// // 		}
// // 	}
// // 	if len(featureItems) == 0 {
// // 		if f.Category == "" {
// // 			return fmt.Errorf("no supported image files (.png, .jpg, .jpeg, .gif) in %s", f.Path)
// // 		} else {
// // 			log.Printf("empty category: %s\n", f.Category)
// // 		}
// // 	}
// // 	rand.Shuffle(len(featureItems), func(i, j int) {
// // 		featureItems[i], featureItems[j] = featureItems[j], featureItems[i]
// // 	})
// // 	f.FeatureItems = featureItems
// // 	return nil
// // }

// func (f *Feature) GetCategoryConfig(category string) *CategoryConfig {
// 	for _, categoryConfig := range f.CategoryConfigs {
// 		if categoryConfig.Category == category {
// 			return &categoryConfig
// 		}
// 	}
// 	return nil
// }

// // IncrementFeatureItemIndex advances the index
// func (f *Feature) IncrementFeatureItemIndex() {
// 	if f.featureItemIndex == nil {
// 		var index int
// 		f.featureItemIndex = &index
// 	}
// 	*f.featureItemIndex++
// 	if *f.featureItemIndex >= len(f.FeatureItems) {
// 		*f.featureItemIndex = 0
// 	}
// }

// func (f *Feature) GetFeatureItemIndex() int {
// 	if f.featureItemIndex == nil {
// 		var index int
// 		f.featureItemIndex = &index
// 	}
// 	return *f.featureItemIndex
// }

func (f *FeatureItem) IsVideo() bool {
	if ext, ok := supportedImageExts[filepath.Ext(f.Path)]; ok && ext == "video" {
		return true
	}
	return false
}
