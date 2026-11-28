import overview from './overview'
import migration from './migration'
import channels from './channels'
import accounts from './accounts'
import resources from './resources'
import ops from './ops'
import settings from './settings'
import audit from './audit'
import promptAudit from './promptAudit'
import cluster from './cluster'
import ingressRisk from './ingressRisk'
import egress from './egress'
import accountInspection from './accountInspection'
import stateDiagnostics from './stateDiagnostics'
import customModelConfig from './customModelConfig'
import commerce from './commerce'

export default {
  ...overview,
  migration,
  ...channels,
  ...accounts,
  ...resources,
  ...ops,
  ...settings,
  ...audit,
  ...promptAudit,
  ...cluster,
  ...ingressRisk,
  ...egress,
  customModelConfig,
  ...accountInspection,
  ...stateDiagnostics,
  commerce,
}
