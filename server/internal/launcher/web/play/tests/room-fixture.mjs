import {readFile} from 'node:fs/promises';
import {assembleBuildings} from '../building-layout.js';
import {assembleInteriors} from '../furniture-layout.js';
const root=new URL('../../../../../../content/',import.meta.url);
export const rawWorld=JSON.parse(await readFile(new URL('world.json',root),'utf8'));
export const buildings=await Promise.all(rawWorld.zones[0].building_ids.map(async id=>JSON.parse(await readFile(new URL(`buildings/${id}.json`,root),'utf8'))));
export const interiors=await Promise.all(buildings.map(async b=>JSON.parse(await readFile(new URL(`interiors/${b.interior_id}.json`,root),'utf8'))));
export const zone=assembleInteriors(assembleBuildings(rawWorld.zones[0],buildings),interiors);
