import { createRouter, createWebHashHistory } from 'vue-router'
import NodesList from './views/NodesList.vue'
import NodePage from './views/NodePage.vue'
import NodeOverview from './views/NodeOverview.vue'
import NodeVolumes from './views/NodeVolumes.vue'
import AccessPage from './views/AccessPage.vue'
import DeployPage from './views/DeployPage.vue'
import StackPage from './views/StackPage.vue'
import StackFilesPage from './views/StackFilesPage.vue'
import SettingsView from './views/SettingsView.vue'
import AddNodePage from './views/AddNodePage.vue'
import AllStacks from './views/AllStacks.vue'
import AllContainers from './views/AllContainers.vue'
import AllSharing from './views/AllSharing.vue'
import AllStorage from './views/AllStorage.vue'

const router = createRouter({
  history: createWebHashHistory(),
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) return savedPosition
    return { top: 0 }
  },
  routes: [
    { path: '/', redirect: '/nodes' },

    {
      path: '/nodes',
      name: 'nodes',
      component: NodesList,
      meta: { title: 'Nodes', nav: 'nodes' },
    },
    {
      path: '/nodes/add',
      name: 'node-add',
      component: AddNodePage,
      meta: { title: 'Install node', nav: 'nodes' },
    },

    // One node, three views, in the order you reach for them.
    {
      path: '/nodes/:id',
      component: NodePage,
      meta: { nav: 'nodes' },
      children: [
        {
          path: '',
          name: 'node',
          component: NodeOverview,
          meta: { title: 'Overview', nav: 'nodes', tab: 'overview' },
        },
        {
          path: 'storage',
          alias: 'volumes',
          name: 'node-storage',
          component: NodeVolumes,
          meta: { title: 'Storage', nav: 'nodes', tab: 'storage' },
        },
        {
          path: 'sharing',
          name: 'node-sharing',
          component: AccessPage,
          meta: { title: 'Sharing', nav: 'nodes', tab: 'sharing' },
        },
      ],
    },

    {
      path: '/nodes/:id/deploy',
      name: 'node-deploy',
      component: DeployPage,
      meta: { title: 'Deploy stack', nav: 'nodes' },
    },
    {
      path: '/nodes/:id/deploy/:slug',
      name: 'node-deploy-template',
      component: DeployPage,
      meta: { title: 'Deploy stack', nav: 'nodes' },
    },
    {
      path: '/containers',
      name: 'containers',
      component: AllContainers,
      meta: { title: 'Containers', nav: 'nodes' },
    },
    {
      path: '/sharing',
      name: 'sharing',
      component: AllSharing,
      meta: { title: 'Sharing', nav: 'nodes' },
    },
    {
      path: '/storage',
      name: 'storage',
      component: AllStorage,
      meta: { title: 'Storage', nav: 'nodes' },
    },
    {
      path: '/stacks',
      name: 'stacks',
      component: AllStacks,
      meta: { title: 'Deployed stacks', nav: 'nodes' },
    },
    {
      path: '/stacks/:stackId',
      name: 'stack',
      component: StackPage,
      meta: { title: 'Stack', nav: 'nodes' },
    },
    {
      path: '/stacks/:stackId/files',
      name: 'stack-files',
      component: StackFilesPage,
      meta: { title: 'Stack files', nav: 'nodes' },
    },

    {
      path: '/settings',
      name: 'settings',
      component: SettingsView,
      meta: { title: 'Settings', nav: 'settings' },
    },

    { path: '/:pathMatch(.*)*', redirect: '/nodes' },
  ],
})

router.afterEach((to) => {
  const title = to.meta?.title
  document.title = title ? `${title} · yantr` : 'yantr'
})

export default router
