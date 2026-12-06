package routing

// DefaultMultimodalModelIDs 是上游媒体分组当前公开的模型目录，
// 供 /v1/models 在尚未同步上游列表时回退，以及分组/账号白名单预填。
func DefaultMultimodalModelIDs() []string {
	return []string{
		// 图片
		"gpt-image-2.6-flare",
		"gpt-image-2.6-sunburst",
		"gpt-image-2.5",
		"gpt-image-2.5-flare",
		"gpt-image-2.5-sunburst",
		"gpt-image-2",
		"seedream",
		"seedream5",
		"grok-imagine-image",
		"grok-imagine-image-2.0",
		"grok-imagine-image-lite",
		"grok-imagine-image-quality",
		"grok-imagine-image-edit",
		// 视频
		"seedance",
		"seedance2.0",
		"seedance2.0-fast",
		"seedance2.0-mini",
		"seedance2.5",
		"dreamina-seedance-2-0",
		"dreamina-seedance-2-5",
		"dreamina-seedance-2-0-mini-260615",
		"dreamina-seedance-2-0-fast-260128",
		"dreamina-seedance-2-0-260128",
		"dreamina-seedance-2-5-260628",
		"dreamina-seedance-2-0-hc",
		"dreamina-seedance-2-5-hc",
		"grok-imagine-video",
		"grok-imagine-video-1.5",
	}
}
