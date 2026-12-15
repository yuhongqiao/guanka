<script setup lang="ts">
import { Bold, CodeXml, Heading2, ImagePlus, List, ListOrdered, Redo2, Undo2, X } from '@lucide/vue'
import { baseKeymap, setBlockType, toggleMark } from 'prosemirror-commands'
import { closeHistory, history, redo, undo } from 'prosemirror-history'
import { keymap } from 'prosemirror-keymap'
import {
  defaultMarkdownParser,
  defaultMarkdownSerializer,
  MarkdownSerializer,
  schema,
} from 'prosemirror-markdown'
import { Fragment } from 'prosemirror-model'
import { liftListItem, splitListItem, wrapInList } from 'prosemirror-schema-list'
import { EditorState, TextSelection, type Command } from 'prosemirror-state'
import { EditorView, type NodeViewConstructor } from 'prosemirror-view'
import 'prosemirror-view/style/prosemirror.css'
import {
  h,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  render,
  shallowRef,
  watch,
  watchEffect,
} from 'vue'
import { useI18n } from 'vue-i18n'
import { imageKey, imageTypes } from './attachments/bodyImages'
import ImagePreview from './attachments/ImagePreview.vue'
import Textarea from './ui/textarea.vue'

const props = defineProps<{
  fieldId?: string
  label?: string
  images: Map<string, File>
  saved?: Map<string, string>
  placeholder?: string
  disabled?: boolean
}>()
const model = defineModel<string>({ required: true })
const { t } = useI18n()
const fieldId = props.fieldId ?? 'req-body'
const sourceId = props.fieldId ? fieldId + '-source' : 'req-source-body'
const host = ref<HTMLDivElement>()
const preview = ref<{ src: string; name: string }>()
const picker = ref<HTMLInputElement>()
const raw = ref(false)
const state = shallowRef<EditorState>()
let view: EditorView | undefined
let lastBody = model.value

// Flush the preceding block before an inline image can emit its own Markdown.
// Otherwise a break can move from the start of this paragraph to the image.
const serializer = new MarkdownSerializer(
  {
    ...defaultMarkdownSerializer.nodes,
    paragraph(state, node) {
      state.write()
      state.renderInline(node)
      state.closeBlock(node)
    },
  },
  defaultMarkdownSerializer.marks,
)

const bold = toggleMark(schema.marks.strong!)
const item = schema.nodes.list_item!
const list =
  (name: string): Command =>
  (s, dispatch) => {
    const pos = s.selection.$from
    return pos.depth >= 2 && pos.node(-2).type.name === name
      ? liftListItem(item)(s, dispatch)
      : wrapInList(schema.nodes[name]!)(s, dispatch)
  }
const heading: Command = (s, dispatch) =>
  setBlockType(
    s.selection.$from.parent.type === schema.nodes.heading
      ? schema.nodes.paragraph!
      : schema.nodes.heading!,
    { level: 2 },
  )(s, dispatch)
const tools = [
  { label: 'undo', title: () => t('requirements.undo'), icon: Undo2, run: undo },
  { label: 'redo', title: () => t('requirements.redo'), icon: Redo2, run: redo },
  { label: 'bold', title: () => t('requirements.bold'), icon: Bold, run: bold },
  { label: 'heading', title: () => t('requirements.heading'), icon: Heading2, run: heading },
  {
    label: 'bullets',
    title: () => t('requirements.bullets'),
    icon: List,
    run: list('bullet_list'),
  },
  {
    label: 'numbers',
    title: () => t('requirements.numbers'),
    icon: ListOrdered,
    run: list('ordered_list'),
  },
] as const

function active(label: string) {
  const s = state.value
  if (!s || label === 'undo' || label === 'redo') return
  const pos = s.selection.$from
  if (label === 'bold') return !!schema.marks.strong!.isInSet(s.storedMarks ?? pos.marks())
  if (label === 'heading') return pos.parent.type === schema.nodes.heading
  return (
    pos.depth >= 2 &&
    pos.node(-2).type.name === (label === 'bullets' ? 'bullet_list' : 'ordered_list')
  )
}

function run(command: Command) {
  if (!view) return
  command(view.state, view.dispatch, view)
  view.focus()
}

const imageView: NodeViewConstructor = (node, editor, getPos) => {
  const dom = document.createElement('span')
  dom.className = 'body-image group relative my-2 block w-fit max-w-full'
  const img = new Image()
  img.alt = String(node.attrs.alt || t('requirements.image'))
  img.className = 'max-h-64 rounded-md border object-contain'
  const key = String(node.attrs.src)
  const stop = watchEffect((cleanup) => {
    const local = props.images.get(key)
    const src = local ? URL.createObjectURL(local) : props.saved?.get(key)
    if (src) img.src = src
    else img.removeAttribute('src')
    if (local && src) cleanup(() => URL.revokeObjectURL(src))
  })
  const zoom = document.createElement('button')
  zoom.type = 'button'
  zoom.className = 'block max-w-full cursor-zoom-in'
  zoom.setAttribute('aria-label', t('attachments.previewName', { name: img.alt }))
  zoom.onclick = () => {
    if (img.src) preview.value = { src: img.src, name: img.alt }
  }
  zoom.append(img)
  const remove = document.createElement('button')
  remove.type = 'button'
  remove.className =
    'absolute top-1 right-1 grid size-7 place-items-center rounded-md border bg-white text-muted shadow-sm opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 hover:text-danger'
  remove.title = t('requirements.removeImage')
  remove.setAttribute('aria-label', remove.title)
  render(h(X, { size: 16 }), remove)
  remove.onclick = () => {
    const pos = getPos()
    if (pos == null || !editor.editable) return
    editor.dispatch(closeHistory(editor.state.tr).delete(pos, pos + node.nodeSize))
    editor.dispatch(closeHistory(editor.state.tr))
    editor.focus()
  }
  dom.append(zoom, remove)
  return {
    dom,
    stopEvent: (event) =>
      remove.contains(event.target as Node) || zoom.contains(event.target as Node),
    destroy() {
      stop()
      render(null, remove)
    },
  }
}

function newState(doc = defaultMarkdownParser.parse(model.value)) {
  return EditorState.create({
    doc,
    plugins: [
      history(),
      keymap({
        'Mod-z': undo,
        'Mod-y': redo,
        'Shift-Mod-z': redo,
        'Mod-b': bold,
        Enter: splitListItem(item),
      }),
      keymap(baseKeymap),
    ],
  })
}

onMounted(() => {
  const doc = defaultMarkdownParser.parse(model.value)
  // Keep non-canonical Markdown (including GFM tables) lossless until the user opts in.
  raw.value = serializer.serialize(doc) !== model.value
  state.value = newState(doc)
  view = new EditorView(host.value!, {
    state: state.value,
    editable: () => !props.disabled,
    attributes: {
      id: fieldId,
      role: 'textbox',
      'aria-label': props.label ?? t('requirement.body'),
      'aria-multiline': 'true',
    },
    nodeViews: { image: imageView },
    transformPastedHTML: () => '',
    dispatchTransaction(tr) {
      if (!view) return
      const next = view.state.apply(tr)
      view.updateState(next)
      state.value = next
      if (tr.docChanged) model.value = lastBody = serializer.serialize(next.doc)
    },
  })
})
onBeforeUnmount(() => view?.destroy())
watch(
  () => props.disabled,
  () => view?.setProps({ editable: () => !props.disabled }),
)
watch(model, (value) => {
  if (!view || raw.value || lastBody === value) return
  lastBody = value
  view.updateState((state.value = newState()))
})
async function toggleSource() {
  raw.value = !raw.value
  if (!raw.value) {
    lastBody = model.value
    view?.updateState((state.value = newState()))
  }
  await nextTick()
  document.getElementById(raw.value ? sourceId : fieldId)?.focus()
}

function insert(files: File[], point?: number) {
  if (!view || props.disabled || !files.length) return
  const images = files.map((file) => {
    const key = imageKey()
    props.images.set(key, file)
    return schema.nodes.image!.create({ src: key, alt: file.name.replace(/[\r\n]/g, ' ') })
  })
  if (raw.value) {
    const input = document.getElementById(sourceId) as HTMLTextAreaElement
    const doc = schema.nodes.doc!.create(null, schema.nodes.paragraph!.create(null, images))
    input.setRangeText(serializer.serialize(doc), input.selectionStart, input.selectionEnd, 'end')
    model.value = input.value
    input.focus()
    return
  }
  const tr = closeHistory(view.state.tr)
  if (point != null) tr.setSelection(TextSelection.near(tr.doc.resolve(point)))
  const start = tr.selection.from
  tr.replaceWith(start, tr.selection.to, Fragment.fromArray(images))
  tr.setSelection(
    TextSelection.near(tr.doc.resolve(Math.min(start + images.length, tr.doc.content.size))),
  )
  view.dispatch(tr.scrollIntoView())
  view.dispatch(closeHistory(view.state.tr))
  view.focus()
}

function take(event: DragEvent | ClipboardEvent) {
  const data = 'clipboardData' in event ? event.clipboardData : event.dataTransfer
  if (!data) return
  if (!data.files.length) {
    if (!raw.value && 'clipboardData' in event && data.getData('text/html')) {
      event.preventDefault()
      view?.pasteText(data.getData('text/plain'))
    }
    return
  }
  const files = Array.from(data.files)
  if (!files.every((f) => imageTypes.includes(f.type))) return
  event.preventDefault()
  event.stopPropagation()
  let point: number | undefined
  if (view && !raw.value) {
    if ('clientX' in event && typeof document.elementFromPoint === 'function') {
      point = view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos
    } else {
      // A keyboard paste can arrive before the browser fires selectionchange.
      const selection = window.getSelection()
      if (
        selection?.isCollapsed &&
        selection.anchorNode &&
        view.dom.contains(selection.anchorNode)
      ) {
        point = view.posAtDOM(selection.anchorNode, selection.anchorOffset)
      }
    }
  }
  insert(files, point)
}
async function closePreview() {
  preview.value = undefined
  await nextTick()
  view?.focus()
}
function choose() {
  if (!picker.value) return
  insert(Array.from(picker.value.files ?? []).filter((file) => imageTypes.includes(file.type)))
  picker.value.value = ''
}
</script>

<template>
  <div
    class="body-editor min-w-0 overflow-hidden rounded-lg border bg-white focus-within:border-primary focus-within:ring-2 focus-within:ring-primary-soft"
    @paste.capture="take"
    @drop.capture="take"
    @dragover.prevent
  >
    <div
      class="flex flex-wrap items-center gap-0.5 border-b bg-canvas px-2 py-1"
      @mousedown.prevent
    >
      <template v-if="!raw">
        <button
          v-for="tool in tools"
          :key="tool.label"
          type="button"
          class="tool"
          :aria-label="tool.title()"
          :title="tool.title()"
          :aria-pressed="active(tool.label)"
          :disabled="disabled || !state || !tool.run(state)"
          @click="run(tool.run)"
        >
          <component :is="tool.icon" :size="16" aria-hidden="true" />
        </button>
        <span class="mx-1 h-4 w-px bg-line" />
      </template>
      <button
        type="button"
        class="tool gap-1.5 px-2 text-sm font-medium text-primary"
        :disabled="disabled"
        @click="picker?.click()"
      >
        <ImagePlus :size="17" aria-hidden="true" />{{ t('requirements.image') }}
      </button>
      <input
        ref="picker"
        type="file"
        hidden
        multiple
        :accept="imageTypes.join(',')"
        @change="choose"
      />
      <button
        type="button"
        class="tool ml-auto"
        :aria-pressed="raw"
        :title="t('requirements.markdown')"
        :aria-label="t('requirements.markdown')"
        :disabled="disabled"
        @click="toggleSource"
      >
        <CodeXml :size="16" aria-hidden="true" />
      </button>
    </div>
    <ImagePreview
      v-if="preview"
      :preview="preview.src"
      :name="preview.name"
      @close="closePreview"
    />
    <Textarea
      v-if="raw"
      :id="sourceId"
      v-model="model"
      rows="8"
      class="border-0 font-mono"
      :aria-label="label ?? t('requirement.body')"
      :disabled="disabled"
    />
    <div
      v-show="!raw"
      ref="host"
      class="md-body relative"
      :data-placeholder="!model ? placeholder : undefined"
    />
  </div>
</template>

<style scoped>
.tool {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 32px;
  height: 30px;
  border-radius: 6px;
}
.tool:hover:not(:disabled),
.tool[aria-pressed='true'] {
  color: var(--color-primary);
  background: var(--color-primary-soft);
}
.tool:disabled {
  opacity: 0.35;
}
.md-body::before {
  content: attr(data-placeholder);
  position: absolute;
  pointer-events: none;
  inset: 12px;
  color: var(--color-faint);
}
.md-body :deep(.ProseMirror) {
  min-height: 152px;
  max-height: 42dvh;
  overflow: auto;
  padding: 12px;
  outline: none !important;
}
.md-body :deep(.ProseMirror > :first-child) {
  margin-top: 0;
}
.md-body :deep(.ProseMirror-selectednode) {
  outline: 2px solid var(--color-primary);
}
</style>
