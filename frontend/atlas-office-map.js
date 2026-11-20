// GCJ-02 office coordinates and the Amap base image use the same projected space.
window.AtlasOfficeMap = {
  mixins:[PostmarkLocale],
  props:['query','read','guest','gallery','assetPath','regionName'],
  emits:['picture'],
  data:()=>({offices:[],located:0,office:null,stamps:[],more:false,detailPage:1,matchedOnly:false,
    loading:false,error:'',detailBusy:false,detailError:'',baseError:false,listed:24,term:'',wanted:'',
    request:null,detailRequest:null}),
  computed:{
    listing(){
      const term=this.term.trim().toLowerCase();
      return term?this.offices.filter(o=>[o.name,o.address,this.regionName(o)].join(' ').toLowerCase().includes(term)):this.offices;
    }
  },
  watch:{query:'refresh',term(){this.listed=24;}},
  mounted(){
    this.markers=new Map();this.refresh();
  },
  beforeUnmount(){
    this.request?.abort();this.detailRequest?.abort();this.removeMap();
  },
  methods:{
    async refresh(){
      this.request?.abort();this.closeOffice();this.removeMap();
      this.offices=[];this.located=0;this.term='';this.listed=24;this.error='';this.baseError=false;this.loading=true;
      const request=this.request=new AbortController();
      try{
        const data=await this.read(this.query+'&offices=1',{signal:request.signal});
        if(request.signal.aborted)return;
        this.offices=Vue.markRaw(data.offices);
        const located=this.offices.filter(o=>o.position);
        this.located=located.length;await this.$nextTick();
        if(request.signal.aborted)return;
        if(located.length)this.drawMap(located);
        if(this.wanted){const key=this.wanted;this.wanted='';this.focusOffice(key);}
      }catch(e){if(!request.signal.aborted)this.error=e.message;}
      finally{if(!request.signal.aborted)this.loading=false;}
    },
    removeMap(){
      clearTimeout(this.paintTimer);this.baseRequest?.abort();this.resize?.disconnect();
      if(this.map){this.map.off('moveend',this.queueBase);this.map.remove();this.map=null;}
      if(this.baseUrl)URL.revokeObjectURL(this.baseUrl);
      this.baseUrl='';this.overlay=null;this.group=null;this.bounds=null;this.markers?.clear();
    },
    drawMap(rows){
      const map=this.map=Vue.markRaw(L.map(this.$refs.map,{minZoom:1,maxZoom:17,scrollWheelZoom:false,zoomSnap:1,maxBounds:[[-85,-180],[85,180]],maxBoundsViscosity:1}));
      map.attributionControl.addAttribution('© 高德地图');
      const group=this.group=Vue.markRaw(L.markerClusterGroup({showCoverageOnHover:false,spiderfyOnMaxZoom:true,maxClusterRadius:42}));
      const bounds=L.latLngBounds([]),markers=[];
      for(const o of rows){
        const [lng,lat]=o.position.split(',').map(Number);
        const title=(o.name||o.address||this.t('未命名网点'))+' · '+o.matched;
        const marker=L.marker([lat,lng],{title,alt:title,icon:L.divIcon({className:'atlas-office-pin',html:String(o.matched),iconSize:[32,32],iconAnchor:[16,16]})});
        marker.on('click',()=>this.openOffice(o));bounds.extend(marker.getLatLng());
        this.markers.set(o.office_key,marker);markers.push(marker);
      }
      this.bounds=Vue.markRaw(bounds);this.fit();group.addLayers(markers);map.addLayer(group);
      map.on('moveend',this.queueBase);
      this.resize=new ResizeObserver(()=>{if(this.map===map){map.invalidateSize();this.queueBase();}});
      this.resize.observe(this.$refs.map);this.queueBase();
    },
    fit(){if(this.map&&this.bounds)this.map.fitBounds(this.bounds,{padding:[32,32],maxZoom:15,animate:false});},
    queueBase(){
      this.baseRequest?.abort();clearTimeout(this.paintTimer);this.paintTimer=setTimeout(()=>this.paintBase(),180);
    },
    async paintBase(){
      const map=this.map;
      if(!map)return;
      const size=map.getSize(),width=Math.max(32,Math.min(1024,size.x)),height=Math.max(32,Math.min(1024,size.y));
      const center=map.wrapLatLng(map.getCenter()),zoom=map.getZoom();
      const lat=Math.max(-85.051128,Math.min(85.051128,center.lat)),lng=center.lng;
      const query=new URLSearchParams({basemap:'1',lng:lng.toFixed(6),lat:lat.toFixed(6),zoom,width,height});
      if(this.guest)query.set('public','1');
      const request=this.baseRequest=new AbortController();
      let nextUrl='';
      try{
        const resp=await fetch('/api/stamp-atlas?'+query,{headers:this.guest?{}:{'X-Admin-Token':PostmarkSession.token()},
          credentials:this.guest?'omit':'same-origin',cache:'no-store',signal:request.signal});
        if(!resp.ok)throw Error('map');
        nextUrl=URL.createObjectURL(await resp.blob());
        const img=new Image();img.src=nextUrl;await img.decode();
        if(map!==this.map||request.signal.aborted)return;
        const mid=map.project([lat,lng],zoom),half=L.point(width/2,height/2);
        const bounds=[map.unproject(mid.subtract(half),zoom),map.unproject(mid.add(half),zoom)];
        if(this.overlay)this.overlay.remove();
        this.overlay=Vue.markRaw(L.imageOverlay(img,bounds,{alt:'',interactive:false}).addTo(map));
        if(this.baseUrl)URL.revokeObjectURL(this.baseUrl);
        this.baseUrl=nextUrl;nextUrl='';this.baseError=false;
      }catch{if(!request.signal.aborted)this.baseError=true;}
      finally{if(nextUrl)URL.revokeObjectURL(nextUrl);}
    },
    focusOffice(key){
      const o=this.offices.find(o=>o.office_key===key);
      if(!o){if(this.loading)this.wanted=key;return;}
      const marker=this.markers.get(key);
      if(marker)this.group.zoomToShowLayer(marker);
      this.openOffice(o);
    },
    openOffice(o){
      this.office=o;this.stamps=[];this.matchedOnly=false;this.detailPage=1;this.more=false;
      this.loadStamps(1);this.$nextTick(()=>this.$refs.heading?.focus());
    },
    closeOffice(){
      this.detailRequest?.abort();this.office=null;this.stamps=[];this.detailError='';this.detailBusy=false;
    },
    async loadStamps(page){
      this.detailRequest?.abort();const request=this.detailRequest=new AbortController();
      this.detailBusy=true;this.detailError='';
      const q=new URLSearchParams(this.query);
      if(!this.matchedOnly){const view=q.get('view');for(const k of [...q.keys()])q.delete(k);q.set('view',view);}
      q.set('office',this.office.office_key);q.set('page',String(page));
      try{
        const data=await this.read(q,{signal:request.signal});if(request.signal.aborted)return;
        this.stamps=page===1?data.rows:this.stamps.concat(data.rows);this.detailPage=page;this.more=data.more;
      }catch(e){if(!request.signal.aborted)this.detailError=e.message;}
      finally{if(!request.signal.aborted)this.detailBusy=false;}
    }
  },
  template:`<div class="atlas-overview">
    <p v-if="error" role="alert">{{t(error)}} <button @click="refresh">{{t('重试')}}</button></p>
    <p v-if="loading" role="status">{{t('正在读取全部网点…')}}</p>
    <template v-if="offices.length"><div class="atlas-heading"><span>{{t('匹配 {0} 个网点，已定位 {1} 个',[offices.length,located])}}</span><button v-if="located" @click="fit">{{t('显示全部点位')}}</button></div></template>
    <div v-show="located" ref="map" class="atlas-interactive-map" :aria-label="t('邮戳网点地图')"></div>
    <p v-if="baseError" role="status">{{t('底图暂不可用，仍可选择网点。')}} <button @click="queueBase">{{t('重试')}}</button></p>
    <details v-if="offices.length" :open="located===0"><summary>{{t('按名称选择网点')}}</summary><label>{{t('查找网点')}}<input type="search" v-model="term"></label>
      <ul class="atlas-office-list"><li v-for="o in listing.slice(0,listed)" :key="o.office_key"><button @click="focusOffice(o.office_key)"><strong>{{o.name||t('未命名网点')}}</strong> · {{o.address||regionName(o)}} · {{t('{0} 枚邮戳',[o.matched])}} <small v-if="!o.position">{{t('未定位')}}</small></button></li></ul>
      <button v-if="listed<listing.length" @click="listed+=24">{{t('更多网点')}}</button></details>
    <section v-if="office" class="atlas-office-stamps"><div class="atlas-heading"><h3 ref="heading" tabindex="-1">{{office.name||t('未命名网点')}}</h3><button @click="closeOffice">{{t('关闭')}}</button></div>
      <p>{{office.address||regionName(office)}} · {{t('共 {0} 枚，符合筛选 {1} 枚',[office.total,office.matched])}}</p>
      <label v-if="office.total>office.matched"><input type="checkbox" v-model="matchedOnly" @change="stamps=[];more=false;loadStamps(1)"> {{t('只看符合筛选的邮戳')}}</label>
      <div class="atlas-cards"><article v-for="r in stamps" :key="r.id"><asset-view v-if="gallery && Number(r.has_photo)" :path="assetPath(r,'thumb')" :label="t('{0}的戳图',[r.stamp_name])" @open="$emit('picture',r)"></asset-view>
        <small v-else>{{t(gallery?'暂无戳图':'没有戳图访问权限。')}}</small><h4>{{r.stamp_name}} <small v-if="r.stamp_no">{{t('（{0}）',[r.stamp_no])}}</small></h4></article></div>
      <p v-if="detailBusy">{{t('正在读取…')}}</p><p v-if="detailError" role="alert">{{t(detailError)}} <button @click="loadStamps(stamps.length?detailPage+1:1)">{{t('重试')}}</button></p>
      <button v-if="more&&!detailError" :disabled="detailBusy" @click="loadStamps(detailPage+1)">{{t('更多邮戳')}}</button>
      <p v-if="!detailBusy&&!detailError&&!stamps.length">{{t('当前范围暂无符合条件的邮戳。')}}</p>
    </section></div>`
};
