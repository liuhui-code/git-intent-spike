// Copyright (c) 2026 sourcegit; MIT, see third_party/sourcegit/LICENSE.
// Simplified adaptation of SourceGit CommitGraph.Generate's unresolved-parent
// lanes. Each row emits incoming/outgoing segments, independent of SVG or DOM.
function historyGraphLayout(commits) {
  const lanes=[], rows=[], segments=[];
  let width=1;
  const contains=new Set(commits.map(c=>c.oid));
  function slot(oid, preferred) {
    let i=lanes.indexOf(oid);
    if(i>=0)return i;
    if(preferred!==undefined&&!lanes[preferred])i=preferred;
    else {i=lanes.findIndex(v=>!v);if(i<0)i=lanes.length;}
    lanes[i]=oid;width=Math.max(width,i+1);return i;
  }
  commits.forEach((commit,row)=>{
    let column=lanes.indexOf(commit.oid);
    const fresh=column<0;
    if(column<0)column=slot(commit.oid);
    const before=lanes.slice();
    before.forEach((oid,i)=>{
      if(!oid)return;
      if(oid===commit.oid&&!fresh)segments.push({x1:i,y1:row,x2:column,y2:row+.5,color:i});
      else if(oid!==commit.oid)segments.push({x1:i,y1:row,x2:i,y2:row+1,color:i});
    });
    lanes[column]=null;
    commit.parents.forEach((oid,i)=>{
      const lane=slot(oid,i===0?column:undefined);
      segments.push({x1:column,y1:row+.5,x2:lane,y2:row+1,color:lane});
    });
    rows.push({column,oid:commit.oid,root:commit.parents.length===0});
  });
  const outside=lanes.map((oid,column)=>({oid,column})).filter(v=>v.oid&&!contains.has(v.oid));
  return {rows,segments,width,outside};
}
