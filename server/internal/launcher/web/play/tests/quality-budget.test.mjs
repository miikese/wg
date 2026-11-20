import test from 'node:test';
import assert from 'node:assert/strict';
import {LowQualityBudget} from '../quality-budget.js';

test('overload lowers resolution gradually and preserves the minimum pixel budget',()=>{
  const budget=new LowQualityBudget();
  assert.equal(budget.ratio,1);
  const first=budget.sample(20,2000);
  assert.ok(first<1&&first>.7);
  for(let now=4000;now<=40000;now+=2000)budget.sample(15,now);
  assert.equal(budget.ratio,.7);
});

test('stable rendering restores resolution slowly with a full-resolution ceiling',()=>{
  const budget=new LowQualityBudget();
  for(let now=2000;now<=6000;now+=2000)budget.sample(20,now);
  const low=budget.ratio;
  budget.sample(30,8000);assert.equal(budget.ratio,low);
  budget.sample(30,16000);assert.ok(budget.ratio>low&&budget.ratio<1);
  for(let now=18000;now<=120000;now+=2000)budget.sample(30,now);
  assert.equal(budget.ratio,1);
});

test('short intervals and invalid or regressed timing cannot change resolution',()=>{
  const budget=new LowQualityBudget();
  for(const [fps,now] of [[20,500],[20,1000],[NaN,2000],[Infinity,2000],[-1,2000],[20,NaN],[20,-1]])assert.equal(budget.sample(fps,now),1);
  budget.sample(20,2000);const reduced=budget.ratio;
  assert.equal(budget.sample(10,2100),reduced);
  assert.equal(budget.sample(10,1000),reduced);
});

test('selecting quality again resets the budget and its recovery timer',()=>{
  const budget=new LowQualityBudget();budget.sample(20,2000);
  budget.reset(5000);
  assert.equal(budget.ratio,1);
  assert.equal(budget.sample(20,5500),1);
  assert.ok(budget.sample(20,7000)<1);
});

test('time in a background tab does not count as stable rendering',()=>{
  const budget=new LowQualityBudget();
  for(let now=2000;now<=6000;now+=2000)budget.sample(20,now);
  const before=budget.ratio;budget.pause(20000);
  assert.equal(budget.ratio,before);
  assert.equal(budget.sample(30,22000),before);
  assert.ok(budget.sample(30,30000)>before);
});
