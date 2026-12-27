package wardrobe

import "github.com/project-mission/project-mission/server/internal/protocol"

// Appearance resolves owned equipped item IDs to content asset keys for public rendering.
func (s State) Appearance() protocol.Appearance {
	var appearance protocol.Appearance
	for _, item := range s.Items {
		if s.Equipped[item.Slot] != item.ID {
			continue
		}
		switch item.Slot {
		case "head":
			appearance.Head = item.AssetKey
		case "top":
			appearance.Top = item.AssetKey
		case "bottom":
			appearance.Bottom = item.AssetKey
		case "shoes":
			appearance.Shoes = item.AssetKey
		case "accessory":
			appearance.Accessory = item.AssetKey
		case "vest":
			appearance.Vest = item.AssetKey
		case "full_skin":
			appearance.FullSkin = item.AssetKey
		}
	}
	return appearance
}
