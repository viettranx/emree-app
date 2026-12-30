// The models page for the fake Go side. Names, sizes and levels are those of the real catalogue; the machines are made up.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const GiB = 1024 ** 3;
const catalogue = JSON.parse(readFileSync(join(import.meta.dirname, '../../catalogue/catalogue.json'), 'utf8'));

export const MACHINES = {
  mac: { system: 'macOS 26.1', cpu: 'Apple M2', ram: 16 * GiB, vendor: 'apple', gpu: 'Apple M2', gpu_memory: 16 * GiB, unified: true, disk_free: 120_400_000_000, unused: '' },
  nvidia: { system: 'Windows 11', cpu: 'Intel(R) Core(TM) i7-13700K', ram: 31.8 * GiB, vendor: 'nvidia', gpu: 'NVIDIA GeForce RTX 4060', gpu_memory: 8 * GiB, unified: false, disk_free: 375_000_000_000, unused: '' },
  rtx5070: { system: 'Windows 11', cpu: 'Intel(R) Core(TM) i7-13700K', ram: 31.8 * GiB, vendor: 'nvidia', gpu: 'NVIDIA GeForce RTX 5070', gpu_memory: 12 * GiB, unified: false, disk_free: 375_000_000_000, unused: '' },
  noDriver: { system: 'Ubuntu 26.04', cpu: 'Intel(R) Core(TM) i7-13700K', ram: 31.8 * GiB, vendor: 'nvidia', gpu: '', gpu_memory: 0, unified: false, disk_free: 120_000_000_000, unused: 'card NVIDIA', driver: 'missing', driver_version: '' },
  oldDriver: { system: 'Ubuntu 26.04', cpu: 'Intel(R) Core(TM) i7-13700K', ram: 31.8 * GiB, vendor: 'nvidia', gpu: '', gpu_memory: 0, unified: false, disk_free: 120_000_000_000, unused: 'NVIDIA GeForce RTX 5070', driver: 'old', driver_version: '535.183' },
  rtx5090: { system: 'Ubuntu 26.04', cpu: 'Intel(R) Core(TM) i7-13700K', ram: 31.8 * GiB, vendor: 'nvidia', gpu: 'NVIDIA GeForce RTX 5090', gpu_memory: 31.5 * GiB, unified: false, disk_free: 120_000_000_000, unused: '' },
  amd: { system: 'Windows 11', cpu: 'AMD Ryzen 7 7700X 8-Core Processor', ram: 32 * GiB, vendor: 'amd', gpu: 'AMD Radeon RX 7600', gpu_memory: 8 * GiB, unified: false, disk_free: 90_000_000_000, unused: '' },
  office: { system: 'Windows 11', cpu: 'Intel(R) Core(TM) i5-1235U', ram: 7.8 * GiB, vendor: '', gpu: '', gpu_memory: 0, unified: false, disk_free: 34_000_000_000, unused: '' },
  unusedCard: { system: 'Windows 11', cpu: 'Intel(R) Core(TM) i7-13700K', ram: 31.8 * GiB, vendor: 'nvidia', gpu: '', gpu_memory: 0, unified: false, disk_free: 375_000_000_000, unused: 'NVIDIA GeForce RTX 4060' },
  otherCard: { system: 'Windows 11', cpu: 'AMD Ryzen 7 7700X 8-Core Processor', ram: 32 * GiB, vendor: 'amd', gpu: 'AMD Radeon RX 7600', gpu_memory: 8 * GiB, unified: false, disk_free: 90_000_000_000, unused: 'NVIDIA GeForce GTX 1060' },
  unknown: { system: ' ', cpu: '', ram: 0, vendor: '', gpu: '', gpu_memory: 0, unified: false, disk_free: 0, unused: '' },
};

/** A model of experts on a card that is too small for all of it. */
export const partly = (id, need, inRAM, usable) => ({ ...fitOf(id, need, usable, 'ready'), expert_layers: 11, in_ram: inRAM, reasons: [{ code: 'experts_in_ram', values: { size: inRAM } }] });

function fitOf(id, need, usable, status) {
  const base = { model: id, context: 16384, status, reasons: [], on: 'gpu', vision_on_cpu: false, tight: false, expert_layers: 0, in_ram: 0, need, usable, memory_estimated: true, speed_estimated: true, output_tps: 0, read_seconds: 0 };
  if (need > usable) {
    const sizes = [16, 24, 32, 48, 64, 96, 128];
    const mac = sizes.find((size) => size * GiB * 0.65 >= need) ?? 0;
    const gpu = [8, 12, 16, 24, 32, 48].find((size) => size * GiB >= need + GiB) ?? 0;
    return { ...base, status: 'locked', reasons: [{ code: 'memory_too_small', values: { need, usable } }], lowest: { gpu, mac, ram: 0 } };
  }
  if (status === 'slow') return { ...base, on: 'cpu', reasons: [{ code: 'tight', values: { left: 0.3 * GiB } }, { code: 'runs_on_cpu' }], lowest: { gpu: 8, mac: 16, ram: 0 } };
  return base;
}

const ROLES = ['chat', 'translate', 'speech', 'ocr'];

/** changes: model id -> fields that differ. */
export function modelsView({ machine = 'mac', usable = 10.7 * GiB, slow = false, fast = false, best = ['sea-lion-v5-9b-q4', 'hy-mt3-7b-q4', 'whisper-large-v3-q8', 'paddleocr-vl-1.8'], changes = {}, ...view } = {}) {
  const packs = Object.fromEntries(catalogue.engines.map(({ id, files }) => [id, files]));
  const models = catalogue.models
    .filter(({ engine }) => !engine || fast)
    .filter(({ roles }) => roles.some((role) => ROLES.includes(role)))
    .map(({ id, family, name_vi, quant, quality, roles, files, memory, unverified = [], starter = false, engine }) => {
      const size = [...(packs[engine] ?? []), ...files].reduce((sum, file) => sum + (file.size ?? 0), 0);
      const mine = roles.filter((role) => ROLES.includes(role));
      return {
        id, family, name: name_vi, quant, tier: quality.tier, label: quality.label_vi, size, roles: mine, own_engine: !!engine, broken: false, voice: !!memory.processor, hears: false,
        starter, installed: false, measured: false, offered: !(mine.includes('speech') && unverified.length), best_for: best.includes(id) ? mine : [], used_for: [], chosen_for: [],
        fit: memory.processor ? fitOf(id, memory.peak_gib * GiB, 8 * GiB, 'ready') : fitOf(id, size + 1.1 * GiB, usable, slow ? 'slow' : 'ready'), download: null, ...changes[id],
      };
    });
  return { machine: MACHINES[machine], engine_ready: true, models, ...view };
}

export function modelCalls(state) {
  const find = (id) => state.models.models.find((model) => model.id === id);
  const move = (id, change) => ((find(id).download = change && { id, bytes_done: 0, bytes_total: find(id).size, speed: 0, ...find(id).download, ...change }), true);
  return {
    'ModelsService.GetModels': () => state.models,
    'ModelsService.GetLoad': () => ({ cpu: 12, gpu: 87, ram: 64, ...state.load }),
    'ModelsService.Download': (id) => move(id, { state: 'queued' }),
    'ModelsService.Pause': (id) => move(id, { state: 'paused' }),
    'ModelsService.Resume': (id) => move(id, { state: 'queued' }),
    'ModelsService.Cancel': (id) => move(id, null),
    'ModelsService.Remove': (id) => ((find(id).installed = false), true),
    'ModelsService.UseFor': (role, id) => {
      for (const model of state.models.models) {
        if (id) model.used_for = model.id === id ? [role] : model.used_for.filter((one) => one !== role);
        model.chosen_for = model.id === id ? [role] : model.chosen_for.filter((one) => one !== role);
      }
      return true;
    },
    'DriverService.Status': () => state.driver ?? { state: '', can_install: true, least: 580 },
    'DriverService.Install': () => ((state.driver = { can_install: true, least: 580, state: 'restart' }), true),
    'DriverService.Reboot': () => true,
    'ModelsService.PickAndImport': () => state.imported,
  };
}
