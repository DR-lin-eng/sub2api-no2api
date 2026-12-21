package middleware

import "github.com/DR-lin-eng/sub2api-no2api/internal/domain"

// Called only after CloneForRequest: preserve binding order while ensuring
// native requests cannot authorize, bill, or fail over through a chat-only group.
func filterSystemOneGroupBindings(apiKey *domain.APIKey) {
	if apiKey == nil || len(apiKey.GroupBindings) == 0 {
		return
	}
	bindings := make([]domain.APIKeyRuntimeGroupBinding, 0, len(apiKey.GroupBindings))
	for _, binding := range apiKey.GroupBindings {
		if binding.Group != nil && (domain.PlatformSupportsSystemOne(binding.Group.Platform) || binding.Group.Platform == domain.PlatformComposite) {
			bindings = append(bindings, binding)
		}
	}
	apiKey.GroupBindings = bindings
	apiKey.Group, apiKey.GroupID = nil, nil
}
