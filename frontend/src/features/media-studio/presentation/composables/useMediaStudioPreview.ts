export type MediaStudioModeId = 'image' | 'video' | 'chat'

export interface MediaStudioMode {
  id: MediaStudioModeId
  iconName: 'grid' | 'play' | 'chatBubble'
  available: boolean
}

const mediaStudioModes: MediaStudioMode[] = [
  { id: 'image', iconName: 'grid', available: true },
  { id: 'video', iconName: 'play', available: true },
  { id: 'chat', iconName: 'chatBubble', available: true },
]

export function useMediaStudioPreview() {
  function getModeById(id: MediaStudioModeId): MediaStudioMode {
    return mediaStudioModes.find((mode) => mode.id === id) ?? mediaStudioModes[0]
  }

  return {
    modes: mediaStudioModes,
    getModeById,
  }
}
