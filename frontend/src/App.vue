<template>
  <el-container>
    <div id="menu" @dblclick="onMenuClick">
      <div class="control" >
        <button @click="openRelease()"><img src="../public/CloudDownLoad.svg"  alt="" width="24" height="24"/></button>
        <button @click="Window.Minimise()"><el-icon><SemiSelect/></el-icon></button>
        <button @click="toggleFullScreen">
          <el-icon v-if="isFullScreen" ><CopyDocument/></el-icon>
          <el-icon v-else><FullScreen/></el-icon>
        </button>
        <button @click="Window.Hide()"><el-icon><CloseBold/></el-icon></button>
      </div>
    </div>
    <div class="card">
       <el-card>
         <div class="config">
           <div class="config-item">
             <div class="config-box">
               <el-input class="config-input" :class="{'is-active': count > 0}" type="number" :min="1" :max="65536" v-model.number="count" placeholder=" " />
               <label class="config-label"  >监听端口</label>
               <el-switch v-model="start"
                          inline-prompt :active-text="activeText"
                          :inactive-text="inactiveText"
                          @change="start ? StartListen() : Stop()"
                          style="--el-switch-on-color: #13ce66; --el-switch-off-color: #ff4949">
                <template #active-action>
                  <el-icon class="is-loading"><Loading /></el-icon>
                </template>
                <template #inactive-action>
                  <el-icon><CloseBold /></el-icon>
                </template>
               </el-switch>
             </div>
             <div>
               <el-button class="config-button" @click="addMapping()">添加映射</el-button>
               <el-button class="config-button" @click="SaveConfig()">保存</el-button>
             </div>
           </div>
         </div>
         <hr>
         <div class="map">
           <el-table :data="formData" :row-key="row => row.id">
             <el-table-column align="center" label="前缀" prop="prefix">
               <template #default="scope">
                 <el-input class="config-input" :class="{'is-active': scope.row.prefix}" v-model="scope.row.prefix" placeholder=" "/>
               </template>
             </el-table-column>
             <el-table-column align="center" label="端口" prop="port">
               <template #default="scope">
                 <el-input class="config-input" type="number"
                           :class="{'is-active': scope.row.port}"
                           :disabled="!!String(scope.row.target || '').trim()"
                           :model-value="scope.row.port || undefined"
                           @update:model-value="v => scope.row.port = v === '' || v === null ? Number(0) : Number(v)"
                           placeholder=" "/>
               </template>
             </el-table-column>
              <el-table-column align="center" label="静态资源" prop="target">
                <template #header>
                  <div class="tooltip-style">
                    <span>静态资源</span>
                    <el-tooltip content="绝对路径" placement="top">
                      <el-icon><InfoFilled /></el-icon>
                    </el-tooltip>
                  </div>
                </template>
                <template #default="scope">
                  <el-input class="config-input"
                            :class="{'is-active': scope.row.target}"
                            :disabled="Number(scope.row.port) > 0"
                            v-model="scope.row.target" placeholder=" "/>
                </template>
              </el-table-column>
             <el-table-column align="center" label="分离前缀" prop="strip" :icon="InfoFilled">
               <template #header>
                <div class="tooltip-style">
                  <span>剥离前缀</span>
                  <el-tooltip content="开启后转发时去掉该前缀，上游收到不含前缀的路径" placement="top">
                    <el-icon><InfoFilled /></el-icon>
                  </el-tooltip>
                </div>
               </template>
               <template #default="scope">
                 <el-switch v-model="scope.row.strip" inline-prompt active-text="是" inactive-text="否"/>
               </template>
             </el-table-column>
             <el-table-column align="center" label="状态" prop="status">
               <template #default="scope">
                 <el-tag :round="true" :type="scope.row.status ? 'success' : 'danger'">{{scope.row.statusMessage}}</el-tag>
               </template>
             </el-table-column>
             <el-table-column align="center" label="操作" prop="action">
               <template #default="scope">
                 <el-button round size="small" type="danger" :icon="Delete" @click="deleteMapping(scope.row.id)"></el-button>
               </template>
             </el-table-column>
           </el-table>
         </div>
         <div class="log-view">
           <el-table :data="data" align="center" :row-key="row => row.id" show-overflow-tooltip>
             <el-table-column align="center" label="时间" width="160" prop="time"></el-table-column>
             <el-table-column align="center" label="等级" prop="level">
               <template #default="scope">
                 <el-tag :round="true" :type="Level[scope.row.level].color">{{scope.row.level}}</el-tag>
               </template>
             </el-table-column>
             <el-table-column align="center" label="前缀" prop="prefix"></el-table-column>
             <el-table-column align="center" label="映射" prop="mapping"></el-table-column>
             <el-table-column align="center" label="请求方法" prop="requestMethod">
               <template #default="scope">
                 <el-tag :round="true" :type="Method[scope.row.requestMethod].color">{{scope.row.requestMethod}}</el-tag>
               </template>
             </el-table-column>
             <el-table-column align="center" label="响应状态" prop="responseStatus">
               <template #default="scope">
                 <el-tag :round="true" :type="(Number(scope.row.responseStatus) || 500) > 400 ? 'danger' : 'success'">{{scope.row.responseStatus}}</el-tag>
               </template>
             </el-table-column>
             <el-table-column align="center" label="详情">
               <template #default="scope">
                 <el-link size="small" type="primary" :underline="'never'" @click="openDialog(scope.row.id)" >详情</el-link>
               </template>
             </el-table-column>
           </el-table>
         </div>
       </el-card>
    </div>
  </el-container>
  <el-dialog align-center v-model="dialogVisible" title="日志详情" width="80%" :before-close="closeDialog">
    <el-descriptions class="log-detail-desc" :column="2" :border="true">
      <el-descriptions-item
        align="center"
        label-width="120"
        v-for="detail in detailColumn"
        :key="detail.id"
        :label="detail.label"
        :span="detail.value === 'requestBody' || detail.value === 'responseBody' ? 2 : 1"
      >
        <div
          class="log-detail-value"
          :class="{ 'is-body': detail.value === 'requestBody' || detail.value === 'responseBody' }"
          @click="detail.value === 'requestBody' || detail.value === 'responseBody' ? openBodyView(detail.value) : undefined"
        >
          <el-tag :round="true" v-if="detail.value === 'level'" :type="Level[detailData?.level || 'UNKNOWN'].color">{{ detailData?.[detail.value] }}</el-tag>
          <el-tag :round="true" v-else-if="detail.value === 'requestMethod'" :type="Method[detailData?.requestMethod || 'UNKNOWN'].color">{{ detailData?.[detail.value] }}</el-tag>
          <el-tag :round="true" v-else-if="detail.value === 'responseStatus'" :type="(Number(detailData?.responseStatus || 500)) > 400 ? 'danger' : 'success'">{{ detailData?.[detail.value] }}</el-tag>
          <template v-else-if="detail.value === 'requestBody' || detail.value === 'responseBody'">
            <div class="log-detail-body-head">
              <span>点击放大查看</span>
              <el-icon><FullScreen /></el-icon>
            </div>
            <pre class="log-detail-body">{{ formatBody(detailData?.[detail.value]) }}</pre>
          </template>
          <span v-else>{{ detailData?.[detail.value] }}</span>
        </div>
      </el-descriptions-item>
    </el-descriptions>
  </el-dialog>

  <el-dialog
    align-center
    v-model="bodyViewVisible"
    :title="bodyViewTitle"
    width="92%"
    class="log-body-dialog"
    destroy-on-close
  >
    <pre class="log-body-fullscreen">{{ bodyViewContent }}</pre>
  </el-dialog>

  <el-dialog v-model="release" title="更新中心" width="80%" :before-close="closeRelease">
    <el-descriptions class="release-desc" :column="2" label-width="120" :border="true">
      <el-descriptions-item label="当前版本">
        <el-tag type="success">{{ releaseData?.currentVersion }}</el-tag>
      </el-descriptions-item>
      <el-descriptions-item label="最新版本">
        <el-tag type="primary">{{ releaseData?.latestVersion }}</el-tag>
      </el-descriptions-item>
      <el-descriptions-item label="更新日志" :span="2" v-loading="isLoading">
        <pre class="release-notes">{{ releaseData?.releaseNotes || '暂无' }}</pre>
      </el-descriptions-item>
    </el-descriptions>

    <div v-if="updating || isDownload" style="margin-top:16px;">
      <div style="margin-bottom:8px;">{{ progressMessage }}</div>
      <div style="margin-bottom:4px;">下载</div>
      <el-progress :percentage="downloadPercent" :stroke-width="12" />
    </div>

    <template #footer>
      <el-button @click="closeRelease">取消</el-button>
      <el-button type="primary" v-if="releaseData?.hasRelease" :loading="isDownload" @click="downloadRelease()">重启并更新</el-button>
    </template>
  </el-dialog>
  <LoadingColor :is-loading="isLoading" />
</template>

<script setup lang="ts">
import {Events, Window} from "@wailsio/runtime";
import {CloseBold, CopyDocument, Delete, FullScreen, InfoFilled, Loading, SemiSelect} from "@element-plus/icons-vue";
import {data, detailColumn, detailData} from "./data/log.data";
import {
  addMapping,
  formData,
  isFullScreen,
  count,
  start,
  deleteMapping,
  dialogVisible,
  closeDialog, openDialog
} from "./data/config.data";
import {
  activeText,
  GetListen,
  inactiveText,
  LoadConfig,
  SaveConfig,
  StartListen,
  Stop
} from "./api/config.api";
import {computed, onMounted, onUnmounted, ref} from "vue";
import {formatBody, GetLog, GetLogList} from "./api/log.api";
import {
  closeRelease,
  downloadPercent,
  installPercent,
  isDownload,
  isLoading, progressMessage,
  release,
  releaseData, updating
} from "./data/release.data";
import {downloadRelease, openRelease} from "./api/release.api";
import type {Log} from "./data/log.data";

const bodyViewVisible = ref(false)
const bodyViewKey = ref<'requestBody' | 'responseBody'>('requestBody')
const bodyViewTitle = computed(() => bodyViewKey.value === 'requestBody' ? '请求体' : '响应体')
const bodyViewContent = computed(() => formatBody(detailData.value?.[bodyViewKey.value]))
const openBodyView = (key: keyof Log) => {
  if (key !== 'requestBody' && key !== 'responseBody') return
  bodyViewKey.value = key
  bodyViewVisible.value = true
}

const Method:Record<string,{color:"success" | "info" | "warning" | "danger"}> = {
  GET:{color:'success'},
  POST:{color:'info'},
  PUT:{color:'warning'},
  DELETE:{color:'danger'},
  UNKNOWN:{color:'info'}
}
const Level:Record<string,{color:"success" | "info" | "warning" | "error"}> = {
  DEBUG:{color:'info'},
  INFO:{color:'success'},
  WARN:{color:'warning'},
  ERROR:{color:'error'},
  UNKNOWN:{color:'info'}
}
const toggleFullScreen = async () => {
  await Window.ToggleMaximise()
  isFullScreen.value = !isFullScreen.value
}
let off:(()=>void) | undefined
// 双击菜单栏切换全屏
const onMenuClick = (event: MouseEvent) => {
  const el = event.target as HTMLElement
  if (el.closest('.control') ) return
  toggleFullScreen()
}

onMounted(()=>{
  LoadConfig()
  GetListen()
  GetLogList()
  off = Events.On("log:updated",(event)=>{
    const res = event.data
    data.value =[res,...data.value]
  })
  off = Events.On("listen:updated", (event) => {
    const res = event.data
    start.value = res.listenStatus
    if (res.listenStatus){
      activeText.value = res.listenMessage
    }else{
      inactiveText.value = res.listenMessage
    }
  })
  off = Events.On("release:progress", (event) => {
    const p = event.data;
    progressMessage.value = p.message || "";
    if (p.stage === "download") downloadPercent.value = p.percent || 0;
    if (p.stage === "install") installPercent.value = p.percent || 0;
  });
})
onUnmounted(() => {
  off?.()
})

</script>
<style scoped src="../src/control.css"/>
<style scoped src="../src/config.css"/>
<style scoped>
.card{
  width: 100%;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.el-card{
  border: none;
  border-radius: 0;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
:deep(.el-card__body){
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding-top: 0;
}
.map{
  flex: 0 0 auto;
  max-height: 40%;
  overflow: auto;
}
.map :deep(.el-table__row .el-input__wrapper.is-focus),
.map .el-input.is-active :deep(.el-input__wrapper){
  box-shadow: 0 0 0 1px #b88230 inset;
}
.log-view{
  margin-top: 1rem;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.log-view .el-table{
  flex: 1;
  min-height: 0;
  width: 100%;
  height: 100%;
}
.tooltip-style{
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 1px;
}
.log-detail-value {
  width: 100%;
  height: 40px;
  max-width: 100%;
  overflow: hidden;
  font-size: 14px;
  text-align: left;
  display: flex;
  align-items: center;
}
.log-detail-value > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 100%;
}
.log-detail-value.is-body {
  height: 112px;
  flex-direction: column;
  align-items: stretch;
  justify-content: flex-start;
  gap: 4px;
  cursor: pointer;
  padding: 4px 0;
  box-sizing: border-box;
}
.log-detail-value.is-body:hover {
  color: var(--el-color-primary);
}
.log-detail-body-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-shrink: 0;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  line-height: 1;
}
.log-detail-value.is-body:hover .log-detail-body-head {
  color: var(--el-color-primary);
}
.log-detail-body{
  margin: 0;
  flex: 1;
  min-height: 0;
  max-width: 100%;
  overflow: hidden;
  white-space: pre-wrap;
  word-break: break-word;
  overflow-wrap: anywhere;
  font-family: Consolas, Monaco, monospace;
  font-size: 12px;
  text-align: left;
  line-height: 1.4;
}
.log-detail-desc :deep(.el-descriptions__table){
  table-layout: fixed;
  width: 100%;
}
.log-detail-desc :deep(.el-descriptions__label),
.log-detail-desc :deep(.el-descriptions__content){
  padding-top: 8px;
  padding-bottom: 8px;
  vertical-align: middle;
  overflow: hidden;
}
.log-detail-desc :deep(.el-descriptions__content){
  height: 56px;
  box-sizing: border-box;
}
.log-detail-desc :deep(.el-descriptions__content:has(.is-body)){
  height: 128px;
}
:deep(.el-dialog){
  margin-top: 5vh;
  margin-bottom: 5vh;
  max-height: 70vh;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
:deep(.el-dialog .el-dialog__body){
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 1rem 20px;
}
:deep(.log-body-dialog){
  max-height: 90vh;
  height: 90vh;
}
:deep(.log-body-dialog .el-dialog__body){
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.log-body-fullscreen{
  margin: 0;
  flex: 1;
  min-height: 0;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-word;
  overflow-wrap: anywhere;
  font-family: Consolas, Monaco, monospace;
  font-size: 13px;
  line-height: 1.5;
  text-align: left;
}
.release-desc :deep(.el-descriptions__table){
  table-layout: fixed;
  width: 100%;
}
.release-notes{
  margin: 0;
  max-width: 100%;
  max-height: 240px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-word;
  overflow-wrap: anywhere;
  font-family: inherit;
}

</style>
