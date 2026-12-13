const path = require('node:path')

const frontendRoot = path.resolve(__dirname, '..')

const normalizePath = (value) => value.split(path.sep).join('/')

const resolveImport = (filename, source) => {
  let relativeTarget

  if (source.startsWith('@/')) {
    relativeTarget = path.posix.normalize(`src/${source.slice(2)}`)
  } else if (source.startsWith('.')) {
    const absoluteTarget = path.resolve(path.dirname(filename), source)
    relativeTarget = normalizePath(path.relative(frontendRoot, absoluteTarget))
  } else {
    return null
  }

  return relativeTarget
}

const getFeatureLocation = (relativeTarget) => {
  const match = relativeTarget.match(/^src\/features\/([^/]+)\/(domain|data|presentation)(?:\/|$)/)
  return match ? { feature: match[1], layer: match[2] } : null
}

const architectureBoundariesRule = {
  meta: {
    type: 'problem',
    docs: {
      description: 'Enforce feature ownership and the direction of layer dependencies.',
    },
    schema: [],
    messages: {
      crossFeature: 'Do not add imports from another feature\'s private presentation layer. Expose a stable owner contract instead.',
      legacy: 'Do not import the retired {{source}} barrel. Import the owning feature or core module directly.',
      reverseLayer: '{{sourceLayer}} code must not import the {{targetLayer}} layer, including through relative paths.',
    },
  },
  create(context) {
    const filename = path.resolve(context.filename)
    const relativeFile = normalizePath(path.relative(frontendRoot, filename))
    const sourceLocation = getFeatureLocation(relativeFile)

    const inspectImport = (node, source) => {
      const target = resolveImport(filename, source)
      if (!target) return
      if (/^src\/(?:api|stores)(?:\/|$)/.test(target)) {
        context.report({ node, messageId: 'legacy', data: { source } })
        return
      }

      const targetLocation = getFeatureLocation(target)
      if (!sourceLocation || !targetLocation) return

      const sourceLayer = sourceLocation.layer
      const targetLayer = targetLocation.layer
      const isReverseLayer =
        (sourceLayer === 'domain' && (targetLayer === 'data' || targetLayer === 'presentation')) ||
        (sourceLayer === 'data' && targetLayer === 'presentation')

      if (isReverseLayer) {
        context.report({
          node,
          messageId: 'reverseLayer',
          data: { sourceLayer, targetLayer },
        })
        return
      }

      if (targetLocation.layer === 'presentation' && targetLocation.feature !== sourceLocation.feature) {
        context.report({ node, messageId: 'crossFeature' })
      }
    }

    const inspectSourceNode = (node) => {
      if (node.source?.type === 'Literal' && typeof node.source.value === 'string') {
        inspectImport(node, node.source.value)
      }
    }

    return {
      ExportAllDeclaration: inspectSourceNode,
      ExportNamedDeclaration: inspectSourceNode,
      ImportDeclaration: inspectSourceNode,
      ImportExpression(node) {
        if (node.source.type === 'Literal' && typeof node.source.value === 'string') {
          inspectImport(node, node.source.value)
        }
      },
    }
  },
}

module.exports = {
  rules: {
    'no-new-debt': architectureBoundariesRule,
  },
}
