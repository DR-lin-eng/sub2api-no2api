package domain

const (
	SettingKeyFrontendAssets = "frontend_assets"
	FrontendAssetLocal       = "local"
	FrontendRegionChina      = "cn"
	FrontendRegionGlobal     = "global"
)

// FrontendAssets controls only hashed UI resources. Origins must be approved by the deployment.
type FrontendAssets struct {
	Enabled       bool   `json:"enabled"`
	ChinaOrigin   string `json:"china_origin"`
	GlobalOrigin  string `json:"global_origin"`
	UnknownRegion string `json:"unknown_region"`
}
