import adminAccessKeys from './adminAccessKeys'
import mcp from './mcp'
import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import admin from './admin'
import misc from './misc'
import studioChatRoles from './studioChatRoles'
import studioAgentHome from './studioAgentHome'

export default {
  adminAccessKeys,
  mcp,
  studioChatRoles,
  studioAgentHome,
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  admin,
  ...misc,
}
