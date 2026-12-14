package battery

import (
	"fmt"
	"strings"
)

// BrandID identifies a recognized peripheral manufacturer with an embedded official monochrome logo.
type BrandID string

const (
	BrandUnknown     BrandID = ""
	BrandMCHOSE      BrandID = "mchose"
	BrandATK         BrandID = "atk"
	Brand8BitDo      BrandID = "8bitdo"
	BrandLogitech    BrandID = "logitech"
	BrandRazer       BrandID = "razer"
	BrandSteelSeries BrandID = "steelseries"
	BrandCorsair     BrandID = "corsair"
	BrandHyperX      BrandID = "hyperx"
	BrandPlayStation BrandID = "playstation"
	BrandSony        BrandID = "sony"
	BrandXbox        BrandID = "xbox"
	BrandApple       BrandID = "apple"
	BrandSamsung     BrandID = "samsung"
	BrandGoogle      BrandID = "google"
	BrandKeychron    BrandID = "keychron"
	BrandASUS        BrandID = "asus"
	BrandJBL         BrandID = "jbl"
	BrandNintendo    BrandID = "nintendo"
	BrandPulsar      BrandID = "pulsar"
	BrandLamzu       BrandID = "lamzu"
	BrandGlorious    BrandID = "glorious"
	BrandRapoo       BrandID = "rapoo"
	BrandAstro       BrandID = "astro"
	BrandRedragon    BrandID = "redragon"
	BrandAttackShark BrandID = "attackshark"
	BrandAula        BrandID = "aula"
	BrandAjazz       BrandID = "ajazz"
	BrandWooting     BrandID = "wooting"
	BrandZaopin      BrandID = "zaopin"
	BrandEndgameGear BrandID = "endgamegear"
	BrandEdifier     BrandID = "edifier"
	BrandFifine      BrandID = "fifine"
	BrandSennheiser  BrandID = "sennheiser"
	BrandBose        BrandID = "bose"
	BrandDareu       BrandID = "dareu"
)

// BrandInfo holds a normalized brand identifier, display label, and whether the official logo
// is already a full wordmark (so UI badges don't duplicate the brand name beside it).
type BrandInfo struct {
	ID         BrandID
	Label      string
	IsWordmark bool
}

// AllBrands returns the ordered list of all 35 supported official peripheral brands.
func AllBrands() []BrandInfo {
	return []BrandInfo{
		{ID: BrandMCHOSE, Label: "MCHOSE"},
		{ID: BrandATK, Label: "ATK"},
		{ID: Brand8BitDo, Label: "8BitDo", IsWordmark: true},
		{ID: BrandLogitech, Label: "Logitech"},
		{ID: BrandRazer, Label: "Razer"},
		{ID: BrandSteelSeries, Label: "SteelSeries"},
		{ID: BrandCorsair, Label: "Corsair"},
		{ID: BrandHyperX, Label: "HyperX", IsWordmark: true},
		{ID: BrandPlayStation, Label: "PlayStation"},
		{ID: BrandSony, Label: "Sony", IsWordmark: true},
		{ID: BrandXbox, Label: "Xbox"},
		{ID: BrandApple, Label: "Apple"},
		{ID: BrandSamsung, Label: "Samsung", IsWordmark: true},
		{ID: BrandGoogle, Label: "Google"},
		{ID: BrandKeychron, Label: "Keychron"},
		{ID: BrandASUS, Label: "ASUS ROG"},
		{ID: BrandJBL, Label: "JBL", IsWordmark: true},
		{ID: BrandNintendo, Label: "Nintendo"},
		{ID: BrandPulsar, Label: "Pulsar"},
		{ID: BrandLamzu, Label: "Lamzu", IsWordmark: true},
		{ID: BrandGlorious, Label: "Glorious", IsWordmark: true},
		{ID: BrandRapoo, Label: "Rapoo", IsWordmark: true},
		{ID: BrandAstro, Label: "Astro", IsWordmark: true},
		{ID: BrandRedragon, Label: "Redragon"},
		{ID: BrandAttackShark, Label: "Attack Shark"},
		{ID: BrandAula, Label: "Aula"},
		{ID: BrandAjazz, Label: "Ajazz"},
		{ID: BrandWooting, Label: "Wooting"},
		{ID: BrandZaopin, Label: "Zaopin", IsWordmark: true},
		{ID: BrandEndgameGear, Label: "Endgame Gear"},
		{ID: BrandEdifier, Label: "Edifier", IsWordmark: true},
		{ID: BrandFifine, Label: "Fifine", IsWordmark: true},
		{ID: BrandSennheiser, Label: "Sennheiser"},
		{ID: BrandBose, Label: "Bose", IsWordmark: true},
		{ID: BrandDareu, Label: "Dareu"},
	}
}

// FindBrandByID returns the BrandInfo matching id, or false if unknown.
func FindBrandByID(id BrandID) (BrandInfo, bool) {
	for _, b := range AllBrands() {
		if b.ID == id {
			return b, true
		}
	}
	return BrandInfo{}, false
}

// ResolveBrand honors a manual override ("none" hides the brand, valid BrandID forces that brand,
// empty falls back to automatic detection via DetectBrand).
func ResolveBrand(d DeviceBattery, override string) BrandInfo {
	ov := strings.ToLower(strings.TrimSpace(override))
	if ov == "none" {
		return BrandInfo{ID: BrandUnknown}
	}
	if ov != "" {
		if b, ok := FindBrandByID(BrandID(ov)); ok {
			return b
		}
	}
	return DetectBrand(d)
}

// DetectBrand resolves the peripheral brand from its name, vendor string, protocol, USB VID, or ID.
// Returns BrandUnknown if no recognized brand matches.
func DetectBrand(d DeviceBattery) BrandInfo {
	haystack := strings.ToLower(strings.TrimSpace(d.Name + " " + d.Vendor + " " + d.Protocol))

	// Name / Vendor / Protocol keyword detection first (handles Bluetooth, renamed, & cloned VIDs)
	switch {
	case strings.Contains(haystack, "mchose"):
		return BrandInfo{ID: BrandMCHOSE, Label: "MCHOSE"}
	case strings.Contains(haystack, "8bitdo"):
		return BrandInfo{ID: Brand8BitDo, Label: "8BitDo", IsWordmark: true}
	case strings.Contains(haystack, "attack shark") || strings.Contains(haystack, "attackshark"):
		return BrandInfo{ID: BrandAttackShark, Label: "Attack Shark"}
	case strings.Contains(haystack, "atk") || strings.Contains(haystack, "vxe"):
		return BrandInfo{ID: BrandATK, Label: "ATK"}
	case strings.Contains(haystack, "redragon") || strings.Contains(haystack, "m916") || strings.Contains(haystack, "king pro") || strings.Contains(haystack, "zeus pro"):
		return BrandInfo{ID: BrandRedragon, Label: "Redragon"}
	case strings.Contains(haystack, "aula"):
		return BrandInfo{ID: BrandAula, Label: "Aula"}
	case strings.Contains(haystack, "ajazz") || strings.Contains(haystack, "a-jazz") || strings.Contains(haystack, "aj139") || strings.Contains(haystack, "aj159") || strings.Contains(haystack, "aj179") || strings.Contains(haystack, "aj199"):
		return BrandInfo{ID: BrandAjazz, Label: "Ajazz"}
	case strings.Contains(haystack, "wooting"):
		return BrandInfo{ID: BrandWooting, Label: "Wooting"}
	case strings.Contains(haystack, "zaopin"):
		return BrandInfo{ID: BrandZaopin, Label: "Zaopin", IsWordmark: true}
	case strings.Contains(haystack, "endgame gear") || strings.Contains(haystack, "endgamegear") || strings.Contains(haystack, "xm2w") || strings.Contains(haystack, "op1w"):
		return BrandInfo{ID: BrandEndgameGear, Label: "Endgame Gear"}
	case strings.Contains(haystack, "edifier"):
		return BrandInfo{ID: BrandEdifier, Label: "Edifier", IsWordmark: true}
	case strings.Contains(haystack, "fifine"):
		return BrandInfo{ID: BrandFifine, Label: "Fifine", IsWordmark: true}
	case strings.Contains(haystack, "sennheiser") || strings.Contains(haystack, "momentum"):
		return BrandInfo{ID: BrandSennheiser, Label: "Sennheiser"}
	case strings.Contains(haystack, "bose") || strings.Contains(haystack, "quietcomfort"):
		return BrandInfo{ID: BrandBose, Label: "Bose", IsWordmark: true}
	case strings.Contains(haystack, "dareu"):
		return BrandInfo{ID: BrandDareu, Label: "Dareu"}
	case strings.Contains(haystack, "logitech") || strings.Contains(haystack, "g pro") || strings.Contains(haystack, "mx master") || strings.Contains(haystack, "mx anywhere") || strings.Contains(haystack, "lightspeed") || strings.Contains(haystack, "g733") || strings.Contains(haystack, "g435") || strings.Contains(haystack, "g535") || strings.Contains(haystack, "g533") || strings.Contains(haystack, "g933") || strings.Contains(haystack, "g935") || strings.Contains(haystack, "g305") || strings.Contains(haystack, "g502"):
		return BrandInfo{ID: BrandLogitech, Label: "Logitech"}
	case strings.Contains(haystack, "razer") || strings.Contains(haystack, "viper") || strings.Contains(haystack, "deathadder") || strings.Contains(haystack, "blackshark") || strings.Contains(haystack, "barracuda") || strings.Contains(haystack, "kraken") || strings.Contains(haystack, "basilisk") || strings.Contains(haystack, "orochi") || strings.Contains(haystack, "nari"):
		return BrandInfo{ID: BrandRazer, Label: "Razer"}
	case strings.Contains(haystack, "steelseries") || strings.Contains(haystack, "arctis") || strings.Contains(haystack, "aerox") || strings.Contains(haystack, "rival "):
		return BrandInfo{ID: BrandSteelSeries, Label: "SteelSeries"}
	case strings.Contains(haystack, "corsair") || strings.Contains(haystack, "virtuoso") || strings.Contains(haystack, "hs80") || strings.Contains(haystack, "hs70") || strings.Contains(haystack, "hs65") || strings.Contains(haystack, "hs55") || strings.Contains(haystack, "dark core") || strings.Contains(haystack, "harpoon") || strings.Contains(haystack, "katar") || strings.Contains(haystack, "ironclaw"):
		return BrandInfo{ID: BrandCorsair, Label: "Corsair"}
	case strings.Contains(haystack, "hyperx") || strings.Contains(haystack, "pulsefire") || strings.Contains(haystack, "cloud flight") || strings.Contains(haystack, "cloud alpha") || strings.Contains(haystack, "cloud stinger"):
		return BrandInfo{ID: BrandHyperX, Label: "HyperX", IsWordmark: true}
	case strings.Contains(haystack, "dualsense") || strings.Contains(haystack, "dualshock") || strings.Contains(haystack, "playstation") || strings.Contains(haystack, "pulse 3d") || strings.Contains(haystack, "pulse elite"):
		return BrandInfo{ID: BrandPlayStation, Label: "PlayStation"}
	case strings.Contains(haystack, "sony") || strings.Contains(haystack, "inzone") || strings.Contains(haystack, "wh-1000") || strings.Contains(haystack, "wf-1000"):
		return BrandInfo{ID: BrandSony, Label: "Sony", IsWordmark: true}
	case strings.Contains(haystack, "xbox") || strings.Contains(haystack, "xinput"):
		return BrandInfo{ID: BrandXbox, Label: "Xbox"}
	case strings.Contains(haystack, "sonix"):
		return BrandInfo{ID: BrandUnknown}
	case strings.Contains(haystack, "airpods") || strings.Contains(haystack, "apple") || strings.Contains(haystack, "magic mouse") || strings.Contains(haystack, "magic keyboard") || strings.Contains(haystack, "beats"):
		return BrandInfo{ID: BrandApple, Label: "Apple"}
	case strings.Contains(haystack, "galaxy buds") || strings.Contains(haystack, "samsung"):
		return BrandInfo{ID: BrandSamsung, Label: "Samsung", IsWordmark: true}
	case strings.Contains(haystack, "pixel buds") || strings.Contains(haystack, "google"):
		return BrandInfo{ID: BrandGoogle, Label: "Google"}
	case strings.Contains(haystack, "keychron"):
		return BrandInfo{ID: BrandKeychron, Label: "Keychron"}
	case strings.Contains(haystack, "rog") || strings.Contains(haystack, "asus"):
		return BrandInfo{ID: BrandASUS, Label: "ASUS ROG"}
	case strings.Contains(haystack, "jbl") || strings.Contains(haystack, "quantum"):
		return BrandInfo{ID: BrandJBL, Label: "JBL", IsWordmark: true}
	case strings.Contains(haystack, "nintendo") || strings.Contains(haystack, "switch pro") || strings.Contains(haystack, "joy-con"):
		return BrandInfo{ID: BrandNintendo, Label: "Nintendo"}
	case strings.Contains(haystack, "pulsar"):
		return BrandInfo{ID: BrandPulsar, Label: "Pulsar"}
	case strings.Contains(haystack, "lamzu"):
		return BrandInfo{ID: BrandLamzu, Label: "Lamzu", IsWordmark: true}
	case strings.Contains(haystack, "glorious"):
		return BrandInfo{ID: BrandGlorious, Label: "Glorious", IsWordmark: true}
	case strings.Contains(haystack, "rapoo"):
		return BrandInfo{ID: BrandRapoo, Label: "Rapoo", IsWordmark: true}
	case strings.Contains(haystack, "astro"):
		return BrandInfo{ID: BrandAstro, Label: "Astro", IsWordmark: true}
	}

	// Fallback to USB VID (from field or "hid:VVVV:PPPP" ID)
	vid := d.VID
	if vid == 0 && strings.HasPrefix(strings.ToLower(d.ID), "hid:") {
		var parsed uint32
		if _, err := fmt.Sscanf(strings.ToLower(d.ID), "hid:%x:", &parsed); err == nil {
			vid = uint16(parsed)
		}
	}
	switch vid {
	case 0x373B:
		return BrandInfo{ID: BrandATK, Label: "ATK"}
	case 0x291D:
		return BrandInfo{ID: BrandMCHOSE, Label: "MCHOSE"}
	case 0x2DC8:
		return BrandInfo{ID: Brand8BitDo, Label: "8BitDo", IsWordmark: true}
	case 0x046D:
		return BrandInfo{ID: BrandLogitech, Label: "Logitech"}
	case 0x1532:
		return BrandInfo{ID: BrandRazer, Label: "Razer"}
	case 0x1038:
		return BrandInfo{ID: BrandSteelSeries, Label: "SteelSeries"}
	case 0x1B1C:
		return BrandInfo{ID: BrandCorsair, Label: "Corsair"}
	case 0x0951:
		return BrandInfo{ID: BrandHyperX, Label: "HyperX", IsWordmark: true}
	case 0x054C:
		if d.Type == TypeGamepad {
			return BrandInfo{ID: BrandPlayStation, Label: "PlayStation"}
		}
		return BrandInfo{ID: BrandSony, Label: "Sony", IsWordmark: true}
	case 0x045E:
		return BrandInfo{ID: BrandXbox, Label: "Xbox"}
	case 0x3434:
		return BrandInfo{ID: BrandKeychron, Label: "Keychron"}
	case 0x0B05:
		return BrandInfo{ID: BrandASUS, Label: "ASUS ROG"}
	case 0x0ECB:
		return BrandInfo{ID: BrandJBL, Label: "JBL", IsWordmark: true}
	case 0x057E:
		return BrandInfo{ID: BrandNintendo, Label: "Nintendo"}
	case 0x3710:
		return BrandInfo{ID: BrandPulsar, Label: "Pulsar"}
	case 0x3554:
		return BrandInfo{ID: BrandLamzu, Label: "Lamzu", IsWordmark: true}
	case 0x3367:
		return BrandInfo{ID: BrandEndgameGear, Label: "Endgame Gear"}
	case 0x31E3:
		return BrandInfo{ID: BrandWooting, Label: "Wooting"}
	case 0x1395:
		return BrandInfo{ID: BrandSennheiser, Label: "Sennheiser"}
	case 0x05A7:
		return BrandInfo{ID: BrandBose, Label: "Bose", IsWordmark: true}
	case 0x260D:
		return BrandInfo{ID: BrandDareu, Label: "Dareu"}
	case 0x24AE:
		return BrandInfo{ID: BrandRapoo, Label: "Rapoo", IsWordmark: true}
	case 0x9886:
		return BrandInfo{ID: BrandAstro, Label: "Astro", IsWordmark: true}
	}

	return BrandInfo{ID: BrandUnknown}
}
