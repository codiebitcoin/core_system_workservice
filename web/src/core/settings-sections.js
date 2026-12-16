export const SETTINGS_SECTIONS = Object.freeze({
  models: { label: '模型', icon: '◈' },
  agents: { label: 'Agent', icon: '◇' },
  memory: { label: '记忆系统', icon: '▥' },
  concurrency: { label: '并发', icon: '≋' },
  scheme: { label: '核心 Scheme', icon: '▤' },
});

export function settingsSectionOf(value) {
  return Object.hasOwn(SETTINGS_SECTIONS, value) ? value : 'models';
}
