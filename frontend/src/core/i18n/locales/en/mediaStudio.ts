export default {
  mediaStudio: {
    title: 'Media Studio',
    description: 'Choose a creation type, describe what you need, adjust aspect ratio and quality, or chat directly with models.',
    tabs: {
      studio: 'Create',
      gallery: 'Gallery'
    },
    modeItems: {
      image: {
        title: 'Image Generation',
        shortTitle: 'Image',
        short: 'Prompt, reference, aspect, and style'
      },
      video: {
        title: 'Video Generation',
        shortTitle: 'Video',
        short: 'First frame, motion, duration, and aspect'
      },
      chat: {
        title: 'Model Chat',
        shortTitle: 'Chat',
        short: 'Upload, drop or paste images and files, then ask follow-up questions'
      },
      disabled: 'Unavailable'
    },
    starters: {
      image: {
        a: {
          title: 'Minimal Product Shot',
          prompt: 'A matte celadon ceramic teacup resting on a warm oak table in soft morning sunlight, minimalist studio lighting, shallow depth of field'
        },
        b: {
          title: 'Cyberpunk Rainy Alley',
          prompt: 'Futuristic Tokyo backstreet on a rainy night, teal and amber neon reflections on wet cobblestones, cinematic wide-angle composition'
        },
        c: {
          title: '3D Glassmorphism Icons',
          prompt: 'A set of floating translucent frosted-glass 3D creative icons on a clean light backdrop, subtle teal highlights, Octane render aesthetic'
        }
      },
      video: {
        a: {
          title: 'Mountain Cloud Aerial',
          prompt: 'Slow cinematic drone push-in over emerald mountain ridges as golden sunrise light breaks through drifting clouds, 24fps'
        },
        b: {
          title: 'Latte Art Macro',
          prompt: 'Slow-motion close-up of silky steamed milk poured into rich espresso forming a tulip pattern, warm natural cafe light'
        },
        c: {
          title: 'Neon Raindrops Timelapse',
          prompt: 'Looking out through a rain-streaked high-rise window at night, sparkling droplets gliding down with blurred city traffic and teal neon bokeh'
        }
      },
      chat: {
        a: {
          title: 'Summarize Documents',
          prompt: 'Summarize the main points, key figures and open questions in the attachments. Name the source file for each finding.'
        },
        b: {
          title: 'Analyze Attached Image',
          prompt: 'Inspect the image I attach: summarize the subject, highlight strengths in composition and color palette, and suggest 3 refinements.'
        },
        c: {
          title: 'Quick Code Review',
          prompt: 'Summarize the top 5 Vue 3 reactivity and rendering pitfalls when building large interactive lists, with concise fixes.'
        }
      }
    },
    chat: {
      greeting: 'Hi, what shall we talk about?',
      placeholder: 'Type a message or attach files. Enter to send, Shift + Enter for a new line.',
      send: 'Send message',
      stop: 'Stop generating',
      thinking: 'Thinking…',
      reasoningTitle: 'Thinking Process',
      copy: 'Copy',
      copied: 'Copied',
      regenerate: 'Regenerate',
      addFiles: 'Attach images or files',
      uploadHint: 'Images, PDF, DOCX, XLS/XLSX, PPTX, text and code. Up to {count} files, {total} MB total, {size} MB each (1 MB for plain text). Up to 100,000 characters of extracted text.',
      reading: 'Reading…',
      original: 'Original PDF',
      textOnly: 'Text only',
      preview: 'Preview text from "{name}"',
      previewText: 'Preview text',
      previewHint: 'The {count} characters below will be sent without images or layout.',
      removeFile: 'Remove "{name}"',
      pdfHint: 'PDFs are sent as original files. Choose a model that supports PDF input.',
      multiTurn: 'Multi-turn',
      multiTurnCount: 'Multi-turn · {count}',
      singleTurn: 'Single-turn',
      includeHistory: 'Include conversation history',
      includeHistoryHint: 'Send recent messages and attachments to the selected model. This may increase usage.',
      systemPrompt: 'System Prompt',
      systemPromptPlaceholder: 'e.g. You are a concise senior designer and engineer…',
      temperature: 'Temperature',
      maxTokens: 'Max Output Tokens',
      defaultValue: 'Default',
      reasoningEffort: 'Reasoning',
      reasoningLevels: {
        default: 'Default',
        low: 'Low',
        medium: 'Medium',
        high: 'High',
        xhigh: 'Extra High',
        max: 'Max'
      }
    },
    lightbox: {
      prev: 'Previous image',
      next: 'Next image',
      zoomIn: 'Zoom in',
      zoomOut: 'Reset zoom'
    },
    composer: {
      appImageBillingModel: 'Billing model',
      appImagesHint: 'The selected model name controls routing and pricing; ChatGPT chooses the image model and dimensions.',
      greeting: 'Hi, what do you want to create?',
      placeholder: 'Describe the image you want to generate, press Ctrl/⌘ + Enter to start.',
      videoPlaceholder: 'Describe the scene, camera motion, and mood, then press Ctrl/⌘ + Enter to generate a video.',
      model: 'Model',
      selectModel: 'Select model',
      searchModels: 'Search models…',
      noMatchingModels: 'No matching models',
      autoSwitchModeHint: 'Choosing an image, video, or chat model switches mode & group automatically',
      rateRange: 'Rate {range}',
      rateDetail: '{rate} rate',
      perImageSuffix: '/img',
      groupCount: '{count} groups',
      selectGroupForModel: 'Choose a group and rate multiplier',
      modelLockedHint: 'Models are locked by the administrator for this group',
      modelLockedEmpty: 'This group uses a locked model allowlist with no available models.',
      advancedParams: 'Advanced',
      modelAttributes: 'Model Attributes',
      applyModel: 'Apply',
      resolution: 'Resolution',
      quality: 'Quality',
      complexity: 'Complexity',
      complexityLevels: { low: 'Low', medium: 'Medium', high: 'High' },
      count: 'Count',
      duration: 'Duration',
      durationIncrease: 'Increase duration',
      durationDecrease: 'Decrease duration',
      customWidth: 'Custom width',
      customHeight: 'Custom height',
      aspectRatio: 'Ratio',
      customAspectRatio: {
        option: 'Custom ratio',
        title: 'Add custom aspect ratio',
        width: 'Horizontal ratio',
        height: 'Vertical ratio',
        hint: 'Use positive integers. The long side cannot be more than 3 times the short side.',
        invalid: 'Enter a valid aspect ratio.',
        add: 'Add'
      },
      selectGroup: 'Select group',
      loadingGroups: 'Loading groups…',
      loadingModels: 'Loading models…',
      noGroups: 'No available groups for your account.',
      manualModelHint: 'The current group did not return any models for this creation type.',
      reload: 'Retry',
      shortHint: 'All groups available to your account are enabled by default. Choose a model to create or chat; history is saved in this browser.',
      unit: 'image',
      countValue: '{count} images',
      durationValue: '{count} seconds',
      send: 'Start generation',
      imageEdit: {
        attachHint: 'Drop or paste reference images, up to 9',
        attachCount: '{count}/{limit} images attached',
        remove: 'Remove image'
      },
      attachmentType: {
        image: 'Image',
        video: 'Video',
        audio: 'Audio',
        chat: 'Image'
      },
      link: {
        kind: 'Reference type',
        placeholder: 'Paste a public media URL',
        add: 'Add link',
        remove: 'Remove reference',
        hint: 'Use publicly accessible file URLs. The links are sent to the provider with the prompt.',
        wrongFormat: 'The link format does not match the selected media type or model.',
        minimum: 'Min {count}',
        total: 'Up to {count} references total',
        inlineTotal: 'Files ≤ {size} MiB total',
        promptCounter: 'Prompt {used}/{limit}',
        required: 'Add at least {count} reference(s) of type {kind}.',
        conflict: 'Required references exceed this model’s limits. Choose another model or contact an administrator.',
        visualRequired: 'Audio requires a reference image or video.',
        invalidResolution: 'This model requires an unsupported resolution. Choose another model.',
        hosting: 'Suggested host · file.sang.pub',
        hostingHint: 'Upload only public images or videos. Paste the direct URL above.',
        invalid: 'Enter a public HTTP or HTTPS URL without a username or password.',
        duplicate: 'This link has already been added.',
        minImages: 'This model requires at least {count} reference images.',
        incompatible: 'Remove references that do not meet this model’s source, format, size or count limits.',
        invalidDuration: 'The model duration conflicts with the group limits. Choose another model.',
        promptTooLong: 'This model allows at most {limit} prompt characters.'
      },
      upload: {
        addHint: 'Add reference files (image / video / audio)',
        arkHint: 'Add an image or WAV/MP3 audio. For video references, send an HTTPS URL through the API.',
        dropHint: 'Drop reference files here (20 MB per file, 32 MB total)',
        disabled: 'The current model does not allow file uploads',
        noTypes: 'The current model has no enabled file types',
        storageUnavailable: 'Browser file preparation is unavailable',
        retry: 'Retry upload',
        rejections: {
          type: '"{name}" is not a supported file type for this model',
          size: '"{name}" exceeds the per-file size limit ({limit} MB)',
          count: '"{name}" exceeds the file count limit ({limit} files)',
          total: '"{name}" would exceed the total size limit ({limit} MB)',
          empty: 'No readable content in "{name}". For scans or image-only documents, try PDF.',
          unreadable: 'Cannot read "{name}". Check the file format and encryption, or save text as UTF-8.',
          characters: 'Adding "{name}" exceeds {limit} text characters. Split the file and try again.',
          complex: '"{name}" expands to too much data. Split the file and try again.',
          missing: 'This browser no longer has "{name}". Attach the file again to send it.',
          history: 'Previous attachment "{name}" was unavailable or too large for this turn and was skipped.'
        }
      },
      estimate: {
        imagePriceMissing: 'Image pricing is missing for this model and size. Ask an administrator to configure model pricing for the group or channel before generating.',
        videoPriceMissing: 'Video pricing is missing for this model and resolution. Ask an administrator to configure model pricing for the group or channel before generating.',
        reservation: 'Estimated hold {amount}',
        loading: 'Estimating cost…',
        value: 'Est. {amount}',
        failed: 'Cost estimate unavailable: {message}'
      }
    },
    session: {
      localHint: 'Session and image results are saved in this browser',
      new: 'New chat',
      sessions: 'Chats',
      sessionsEmpty: 'No saved chats yet',
      untitled: 'New chat',
      deleteConversation: 'Delete chat',
      deleteConfirm: 'Delete this conversation?',
      messageCount: '{count} messages',
      clear: 'Clear',
      select: 'Select',
      selectAll: 'Select all',
      deselectAll: 'Deselect all',
      deleteSelected: 'Delete selected',
      cancelSelect: 'Cancel selection',
      selectMessage: 'Select message',
      selectedCount: '{count} selected',
      backToBottom: 'Back to bottom',
      reuseParams: 'Reuse prompt & params',
      you: 'You',
      studio: 'Media Studio',
      failed: 'Generation failed',
      retry: 'Retry',
      enlargeImage: 'Enlarge image',
      elapsed: 'Took {time}',
      cost: 'Charged {amount}',
      costHeld: 'Reserved {amount}',
      editImage: 'Edit this image',
      noImageResult: 'Task completed, but no preview image was returned.',
      resumePolling: 'Resume polling',
      loadingVideo: 'Video ready. Loading the preview…',
      previewUnavailable: 'Your video is ready, but the preview is unavailable. Fetching it again won’t create another video or charge you again.',
      reloadVideo: 'Fetch video again',
      openVideo: 'Open video on provider site',
      noVideoResult: 'Task completed, but no preview video was returned.'
    },
    jobs: {
      title: 'Generation jobs',
      activeCount: '{count} running',
      toggle: 'Expand or collapse the job list',
      status: {
        queued: 'Queued',
        processing: 'Generating',
        completed: 'Completed',
        failed: 'Failed'
      },
      elapsed: 'Elapsed {time}',
      cost: 'Charged {amount}',
      costHeld: 'Reserved {amount}',
      retry: 'Retry',
      focus: 'Locate',
      dismiss: 'Delete',
      errorCodes: {
        insufficient_quota: 'Insufficient quota, please top up and retry',
        unauthorized: 'Current session cannot access this model',
        rate_limited: 'Too many requests, please retry later',
        content_policy: 'The prompt or attachments failed content moderation',
        timeout: 'Upstream generation timed out, please retry',
        upstream: 'Upstream service error, please retry later',
        network: 'Network connection lost, check your connection and retry',
        unknown: 'Generation failed, please retry'
      }
    },
    gallery: {
      title: 'Gallery',
      subtitle: 'Saved only in this browser for this account, up to 100 works and 512 MB. External links depend on upstream availability.',
      loading: 'Loading gallery…',
      empty: 'No works yet. Finished generations will appear here automatically.',
      emptyFiltered: 'No works match the current filters.',
      untitled: 'Untitled work',
      mediaMissing: 'Media unavailable',
      removeConfirm: 'Delete this work?',
      clearConfirm: 'Clear the entire gallery? This cannot be undone.',
      storageUnavailable: 'This browser does not support local storage, so the gallery is unavailable.',
      clear: 'Clear gallery',
      filters: {
        all: 'All',
        image: 'Images',
        video: 'Videos',
        favoriteOnly: 'Favorites only',
        search: 'Search prompt or model',
        count: '{count} works'
      },
      actions: {
        edit: 'Edit further',
        download: 'Download',
        favorite: 'Favorite',
        unfavorite: 'Remove favorite',
        remove: 'Delete'
      }
    },
  }
}
