import '@xyflow/react/base.css';
import { ReactFlow, SelectionMode, useReactFlow, type Connection, type FinalConnectionState, type IsValidConnection, type Node, type NodeChangeset } from '@xyflow/react';
import { useEffect, useRef, useState, type DragEvent, type MouseEvent } from 'react';
import type { Manifest } from '../../../api/localai/internal/flow';
import { useToast } from '../../../components/toast';
import { t } from '../../../lib/translate';
import type { Wire } from '../graph';
import { Adder, type AdderPlace } from './adder';
import { useAssist } from './assist/assist-context';
import { CanvasBar } from './canvas-bar';
import { indexOfNote, toEdges, toNodes } from './canvas-nodes';
import { addTied, connect, tellRefusal, wireTo, type LooseEnd } from './connect';
import { editNote, moveNodes } from './edit-graph';
import { useEditor, useEditorStore } from './editor-context';
import { isFixed, shownDrawing, shownGraph } from './editor-store';
import { GroupFrames } from './group-frames';
import { DRAG_TYPE } from './node-search';
import { NoteNode } from './note-node';
import { isCalm } from './see-node';
import { NODE_WIDTH, StepNode } from './step-node';
import { WireEdge } from './wire-edge';

const NODE_TYPES = { step: StepNode, note: NoteNode };
const EDGE_TYPES = { wire: WireEdge };
const FIT = { padding: '6%', maxZoom: 1 } as const;
/** Two fingers move the canvas on a Mac; a wheel zooms everywhere else. */
const MAC = /Mac/.test(navigator.userAgent);
const ARIA = {
  'node.a11yDescription.default': t('flow.aria_node'),
  'node.a11yDescription.keyboardDisabled': t('flow.aria_node'),
  'node.a11yDescription.ariaLiveMessage': () => t('flow.aria_moved'),
  'edge.a11yDescription.default': t('flow.aria_wire'),
  'handle.ariaLabel': t('flow.aria_port'),
  'minimap.ariaLabel': t('flow.minimap'),
};

const toWire = ({ source, target, sourceHandle, targetHandle }: Connection | { source: string; target: string; sourceHandle?: string | null; targetHandle?: string | null }): Wire => ({ from: source, out: sourceHandle ?? '', to: target, in: targetHandle ?? '' });

export function Canvas() {
  const store = useEditorStore();
  const toast = useToast();
  const flow = useReactFlow();
  const box = useRef<HTMLDivElement>(null);
  const graph = useEditor(shownGraph);
  const chosen = useEditor((state) => state.nodes);
  const chosenWires = useEditor((state) => state.wires);
  const wires = useEditor((state) => shownDrawing(state).wires);
  const fixed = useEditor(isFixed);
  const marks = useEditor((state) => state.preview?.marks);
  const assisting = useAssist((state) => state.open);
  const [adder, setAdder] = useState<AdderPlace | null>(null);

  // The library changes places many times during one drag. Only the last one goes into the graph; a new graph replaces all of them.
  const [drawn, setDrawn] = useState(() => ({ graph, chosen, nodes: toNodes(graph, chosen, []) }));
  if (drawn.graph !== graph || drawn.chosen !== chosen) setDrawn({ graph, chosen, nodes: toNodes(graph, chosen, drawn.nodes) });

  // The panel of a chosen node takes room from the canvas, which must not cover that node.
  const [only] = chosen.length === 1 ? chosen : [];
  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      const node = only ? flow.getInternalNode(only) : undefined;
      const edge = box.current?.getBoundingClientRect();
      if (!node || !edge) return;
      const { x } = flow.flowToScreenPosition({ x: node.position.x + NODE_WIDTH, y: node.position.y });
      const over = x + 24 - edge.right;
      const view = flow.getViewport();
      if (over > 0) void flow.setViewport({ ...view, x: view.x - over });
    });
    return () => cancelAnimationFrame(frame);
  }, [only, assisting, flow]);

  // The panel of the assistant takes room as well. The library measures the smaller canvas and new nodes first, so this waits a moment.
  useEffect(() => {
    if (!assisting || store.state.nodes.length > 0) return;
    const timer = setTimeout(() => void flow.fitView({ ...FIT, duration: isCalm() ? 0 : 250 }), 60);
    return () => clearTimeout(timer);
  }, [assisting, store, flow]);
  // A draft can change nodes where nobody looks, so the canvas goes to them.
  const touched = Object.keys(marks ?? {}).join(' ');
  useEffect(() => {
    if (!touched) return;
    const timer = setTimeout(() => void flow.fitView({ nodes: touched.split(' ').map((id) => ({ id })), padding: '12%', maxZoom: 0.7, duration: isCalm() ? 0 : 250 }), 80);
    return () => clearTimeout(timer);
  }, [touched, flow]);

  const onNodesChange = (changes: NodeChangeset<Node>) => {
    const nodes = changes.applyTo(drawn.nodes);
    setDrawn((now) => ({ ...now, nodes: changes.applyTo(now.nodes) }));
    if (changes.getByType('select').length > 0) store.select(nodes.filter((node) => node.selected).map(({ id }) => id), store.state.wires);
    const placed = [...changes].flatMap((change) => (change.type === 'position' && !change.dragging && change.position ? [change] : []));
    if (placed.length === 0) return;
    store.edit((now) => {
      const places = new Map(placed.flatMap(({ id, position }) => (position ? [[id, [Math.round(position.x), Math.round(position.y)]] as const] : [])).map(([id, [x, y]]): [string, [number, number]] => [id, [x, y]]));
      let next = moveNodes(now, places);
      for (const [id, pos] of places) if (indexOfNote(id) >= 0) next = editNote(next, indexOfNote(id), (note) => ({ ...note, pos }));
      return next;
    });
  };

  const tie = (wire: Wire) => {
    const answer = connect(store.graph, store.manifests, wire, store.state.plugs);
    if ('refusal' in answer) toast(tellRefusal(answer.refusal), 'err');
    else store.edit(() => answer.graph);
  };
  const isValid: IsValidConnection = (connection) => 'graph' in connect(store.graph, store.manifests, toWire(connection), store.state.plugs);

  const onConnectEnd = (event: globalThis.MouseEvent | TouchEvent, { isValid: valid, fromHandle, toHandle, toNode, to }: FinalConnectionState) => {
    if (valid || !fromHandle || fixed) return;
    const end: LooseEnd = { node: fromHandle.nodeId, port: fromHandle.id ?? '', side: fromHandle.type === 'source' ? 'out' : 'in' };
    if (toHandle) {
      if (toHandle.type === fromHandle.type) return;
      const other = { node: toHandle.nodeId, port: toHandle.id ?? '' };
      return tie(end.side === 'out' ? { from: end.node, out: end.port, to: other.node, in: other.port } : { from: other.node, out: other.port, to: end.node, in: end.port });
    }
    if (toNode) {
      if (toNode.id === end.node || indexOfNote(toNode.id) >= 0) return;
      const wire = wireTo(store.graph, store.manifests, end, toNode.id);
      return wire ? tie(wire) : toast(t('flow.no_free_port'), 'err');
    }
    if (to && 'clientX' in event) setAdder({ x: event.clientX, y: event.clientY, pos: [to.x, to.y], end });
  };

  const add = (manifest: Manifest, [x, y]: [number, number], end: LooseEnd | null) => {
    // The port that was wanted, not the corner of the node, comes to where the wire was dropped.
    const pos: [number, number] = [Math.round(end?.side === 'in' ? x - NODE_WIDTH : x), Math.round(y - (end ? 46 : 0))];
    const added = addTied(store.graph, store.manifests, manifest, pos, end);
    setAdder(null);
    if (!added) return toast(t('flow.full'), 'err');
    store.edit(() => added.graph);
    store.select([added.id]);
  };

  const onPaneClick = (event: MouseEvent) => {
    setAdder(null);
    if (event.detail !== 2 || fixed) return;
    const { x, y } = flow.screenToFlowPosition({ x: event.clientX, y: event.clientY });
    setAdder({ x: event.clientX, y: event.clientY, pos: [x, y], end: null });
  };
  const onDrop = (event: DragEvent) => {
    const manifest = store.manifests[event.dataTransfer.getData(DRAG_TYPE)];
    if (!manifest || fixed) return;
    event.preventDefault();
    const { x, y } = flow.screenToFlowPosition({ x: event.clientX, y: event.clientY });
    add(manifest, [x - NODE_WIDTH / 2, y - 20], null);
  };

  return (
    <div ref={box} data-may-scroll className="canvas-dots relative min-h-0 min-w-0 flex-1 overflow-hidden" onDrop={onDrop} onDragOver={(event) => event.dataTransfer.types.includes(DRAG_TYPE) && event.preventDefault()}>
      <ReactFlow
        nodes={drawn.nodes}
        edges={toEdges(wires, chosenWires)}
        nodeTypes={NODE_TYPES}
        edgeTypes={EDGE_TYPES}
        onNodesChange={onNodesChange}
        onEdgesChange={(changes) => {
          const gone = new Set<string>();
          const more: string[] = [];
          for (const change of changes) if (change.type === 'select') change.selected ? more.push(change.id) : gone.add(change.id);
          if (gone.size + more.length > 0) store.select(store.state.nodes, [...store.state.wires.filter((id) => !gone.has(id)), ...more]);
        }}
        onConnect={(connection) => tie(toWire(connection))}
        onConnectEnd={onConnectEnd}
        isValidConnection={isValid}
        onPaneClick={onPaneClick}
        nodesDraggable={!fixed}
        nodesConnectable={!fixed}
        edgesReconnectable={false}
        deleteKeyCode={null}
        zoomOnDoubleClick={false}
        panOnScroll={MAC}
        selectionMode={SelectionMode.Partial}
        minZoom={0.15}
        maxZoom={1.75}
        fitView
        fitViewOptions={FIT}
        elevateNodesOnSelect
        ariaLabelConfig={ARIA}
        proOptions={{ hideAttribution: true }}
      >
        <GroupFrames nodes={drawn.nodes} />
      </ReactFlow>
      <CanvasBar narrow={assisting} onAdd={() => {
        const at = box.current?.getBoundingClientRect();
        if (!at) return;
        const { x, y } = flow.screenToFlowPosition({ x: at.left + at.width / 2, y: at.top + at.height / 3 });
        setAdder({ x: at.left + 12, y: at.bottom - 60, pos: [x - NODE_WIDTH / 2, y], end: null });
      }} />
      {adder && !fixed && <Adder place={adder} onPick={(manifest) => add(manifest, adder.pos, adder.end)} onClose={() => setAdder(null)} />}
    </div>
  );
}
