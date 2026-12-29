import {createRouter, createWebHashHistory} from 'vue-router'

import AddMachine from '@/views/AddMachine.vue'
import Home from '@/views/Home.vue'
import NodeDetails from '@/views/NodeDetails.vue'
import NotDrawn from '@/views/NotDrawn.vue'
import SaveScan from '@/views/SaveScan.vue'
import ShowChanges from '@/views/ShowChanges.vue'
import ShowScan from '@/views/ShowScan.vue'

// Panels are routes over the page: "back" closes them and a reload keeps them.
export default createRouter({
	// After "#", because the page may be a file on a disk.
	history: createWebHashHistory(),
	routes: [
		{
			path: '/',
			name: 'home',
			component: Home,
			children: [
				{path: 'add', name: 'machine.add', component: AddMachine},
			],
		},
		{
			path: '/machines/:machine/:scan',
			name: 'scan',
			component: ShowScan,
			props: true,
			children: [
				{path: 'node/:id', name: 'node.details', component: NodeDetails, props: ({params}) => ({id: params.id})},
				{path: 'not-drawn', name: 'notDrawn', component: NotDrawn},
				{path: 'changes', name: 'scan.changes', component: ShowChanges, props: true},
				{path: 'save', name: 'scan.save', component: SaveScan},
			],
		},
		{path: '/:pathMatch(.*)*', redirect: {name: 'home'}},
	],
})
