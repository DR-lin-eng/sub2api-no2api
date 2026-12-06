package service

import approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"

// Compatibility names retain the pre-migration application API.
type AvailableChannel = approuting.AvailableChannel

type AvailableGroupRef = approuting.AvailableGroupRef

type ChannelFallbackPricingReader = approuting.ChannelFallbackPricingReader

type ChannelService = approuting.ChannelService

type CompositeRouteDecision = approuting.CompositeRouteDecision

const CompositeRouteEndpointAny = approuting.CompositeRouteEndpointAny

const CompositeRouteEndpointChatCompletions = approuting.CompositeRouteEndpointChatCompletions

const CompositeRouteEndpointCountTokens = approuting.CompositeRouteEndpointCountTokens

const CompositeRouteEndpointDecisions = approuting.CompositeRouteEndpointDecisions

const CompositeRouteEndpointEmbeddings = approuting.CompositeRouteEndpointEmbeddings

const CompositeRouteEndpointGemini = approuting.CompositeRouteEndpointGemini

const CompositeRouteEndpointImages = approuting.CompositeRouteEndpointImages

const CompositeRouteEndpointMessages = approuting.CompositeRouteEndpointMessages

const CompositeRouteEndpointResponses = approuting.CompositeRouteEndpointResponses

const CompositeRouteEndpointVideos = approuting.CompositeRouteEndpointVideos

type CompositeRouteInput = approuting.CompositeRouteInput

const CompositeRouteMatchExact = approuting.CompositeRouteMatchExact

const CompositeRouteMatchPrefix = approuting.CompositeRouteMatchPrefix

type CompositeRoutePreviewRequest = approuting.CompositeRoutePreviewRequest

type CompositeRouteResolver = approuting.CompositeRouteResolver

const CompositeRouteSourceDetector = approuting.CompositeRouteSourceDetector

const CompositeRouteSourceExplicit = approuting.CompositeRouteSourceExplicit

var CompositeRouteSourceFromContext = approuting.CompositeRouteSourceFromContext

var CompositeWSFrameModel = approuting.CompositeWSFrameModel

type CreateChannelInput = approuting.CreateChannelInput

var DefaultClineModelIDs = approuting.DefaultClineModelIDs

var DefaultCommandCodeModelIDs = approuting.DefaultCommandCodeModelIDs

var DefaultMultimodalModelIDs = approuting.DefaultMultimodalModelIDs

var DefaultOpenCodeGoModelIDs = approuting.DefaultOpenCodeGoModelIDs

var DetectModelPlatform = approuting.DetectModelPlatform

var ErrChannelExists = approuting.ErrChannelExists

var ErrChannelNotFound = approuting.ErrChannelNotFound

var ErrCompositeRouteExists = approuting.ErrCompositeRouteExists

var ErrCompositeRouteNotFound = approuting.ErrCompositeRouteNotFound

var ErrGroupAlreadyInChannel = approuting.ErrGroupAlreadyInChannel

var NewChannelService = approuting.NewChannelService

var NewCompositeRouteResolver = approuting.NewCompositeRouteResolver

const PlazaCurrencyCNY = approuting.PlazaCurrencyCNY

type PlazaGroup = approuting.PlazaGroup

type PlazaGroupAccountSource = approuting.PlazaGroupAccountSource

type PlazaListOptions = approuting.PlazaListOptions

type PlazaModel = approuting.PlazaModel

type PlazaModelCapabilities = approuting.PlazaModelCapabilities

type PlazaModelSource = approuting.PlazaModelSource

type PlazaOfficialPricing = approuting.PlazaOfficialPricing

var ProvideChannelService = approuting.ProvideChannelService

var ReplaceModelInBody = approuting.ReplaceModelInBody

var RequestedPublicModelFromContext = approuting.RequestedPublicModelFromContext

var ResolvedTargetPlatformFromContext = approuting.ResolvedTargetPlatformFromContext

var ResolvedUpstreamModelFromContext = approuting.ResolvedUpstreamModelFromContext

var RewriteCompositeRequestModel = approuting.RewriteCompositeRequestModel

type UpdateChannelInput = approuting.UpdateChannelInput

var ValidateChannelTimePricing = approuting.ValidateChannelTimePricing

var ValidateIntervals = approuting.ValidateIntervals

var WithCompositeRouteDecision = approuting.WithCompositeRouteDecision

var WithResolvedTargetPlatform = approuting.WithResolvedTargetPlatform
