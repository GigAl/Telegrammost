package assets

import "fmt"

func SeasonalAsset(key, extension string) ([]byte, error) {
	if key == "default" {
		if extension == "png" {
			return Files.ReadFile("web/logo.png")
		}
		if extension == "ico" {
			return Files.ReadFile("web/app.ico")
		}
	}
	switch key {
	case "winter", "february", "march", "may":
	default:
		return nil, fmt.Errorf("unknown logo")
	}
	return Files.ReadFile("web/seasonal/" + key + "." + extension)
}
