import { useState } from 'react';
import { ActionSteps, freshStep } from './ActionSteps';
import { t } from './strings';
import type { ActionButton, ServiceAction, ServiceSettings } from './types';

const icon = (path: string) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${path}"/></svg>`;
const presets = {
  open: icon('M14 3h7v7m0-7L10 14m0-9H5a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5'),
  start: icon('m6 3 14 9-14 9z'),
  stop: icon('M5 5h14v14H5z'),
  restart: icon('M20 4v6h-6m5-1a8 8 0 1 0 .5 7'),
};
type Preset = keyof typeof presets;
const freshButton = (): ActionButton => ({ svg: '', color: '', hidden: false, confirm_before_run: false });
// User SVG is untrusted. Use this URL only in an image or CSS mask, never as inline markup or an embedded document.
export const svgURL = (svg: string) => 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg);

export function settingsFor(settings?: ServiceSettings): ServiceSettings {
  return {
    icon: settings?.icon || '', open: { ...freshButton(), ...settings?.open },
    actions: settings?.actions || [], check_command: settings?.check_command || '',
    interval_seconds: settings?.interval_seconds || 30,
  };
}

export function ButtonIcon({ button, fallback }: { button: ActionButton; fallback: Preset }) {
  // Image masks isolate user SVG and tint both stroked and filled artwork.
  return <span className="service-button-icon" aria-hidden="true" style={{
    maskImage: `url("${svgURL(button.svg || presets[fallback])}")`, backgroundColor: button.color || '#b2f28a',
  }} />;
}

function ButtonFields({ value, fallback, onChange }: {
  value: ActionButton; fallback: Preset; onChange: (patch: Partial<ActionButton>) => void;
}) {
  const [custom, setCustom] = useState(Boolean(value.svg && !Object.values(presets).includes(value.svg)));
  const [customSVG, setCustomSVG] = useState(custom ? value.svg : '');
  const selected = Object.entries(presets).find(([, svg]) => svg === value.svg)?.[0] || fallback;
  return <>
    <div className="button-appearance">
      <ButtonIcon button={value} fallback={fallback} />
      <label className="field">{t.buttonIcon}<select value={custom ? 'custom' : selected} onChange={event => {
        const choice = event.target.value;
        setCustom(choice === 'custom');
        if (custom) setCustomSVG(value.svg);
        onChange({ svg: choice === 'custom' ? customSVG : presets[choice as Preset] });
      }}>{Object.entries(t.iconPresets).map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label>
      <label className="field">{t.iconColor}<input type="color" value={value.color || '#b2f28a'} onChange={event => onChange({ color: event.target.value })} /></label>
    </div>
    {custom && <label className="field">{t.customSVG}<textarea rows={3} required maxLength={32768} spellCheck={false} value={value.svg} onChange={event => onChange({ svg: event.target.value })} /></label>}
    <label className="action-checkbox"><input type="checkbox" checked={!value.hidden} onChange={event => onChange({ hidden: !event.target.checked })} />{t.visibleButton}</label>
    <label className="action-checkbox"><input type="checkbox" checked={value.confirm_before_run} onChange={event => onChange({ confirm_before_run: event.target.checked })} />{t.confirmBeforeRun}</label>
  </>;
}

export function ServiceSettingsFields({ value, onChange }: { value: ServiceSettings; onChange: (next: ServiceSettings) => void }) {
  const [newIDs, setNewIDs] = useState<string[]>([]);
  function update(patch: Partial<ServiceSettings>) { onChange({ ...value, ...patch }); }
  function updateAction(id: string, patch: Partial<ServiceAction>) {
    update({ actions: value.actions.map(action => action.id === id ? { ...action, ...patch } : action) });
  }
  function addAction() {
    const action = { ...freshButton(), id: crypto.randomUUID(), name: '', steps: [freshStep()] };
    setNewIDs(ids => [...ids, action.id]);
    update({ actions: [...value.actions, action] });
  }
  return <div className="service-settings">
    <label className="field">{t.serviceIcon}<textarea rows={2} maxLength={32768} spellCheck={false} placeholder={'<svg xmlns="http://www.w3.org/2000/svg" …'} value={value.icon} onChange={event => update({ icon: event.target.value })} /></label>
    <h3>{t.activityCheck}</h3>
    <label className="field">{t.checkCommand}<textarea className="action-command-input" rows={2} maxLength={16384} spellCheck={false} value={value.check_command} onChange={event => update({ check_command: event.target.value })} /><span className="hint">{t.checkHint}</span></label>
    <label className="field">{t.checkInterval}<input type="number" min={1} max={86400} required disabled={!value.check_command.trim()} value={value.interval_seconds || ''} onChange={event => update({ interval_seconds: Number(event.target.value) })} /></label>
    <h3>{t.serviceActions}</h3>
    <details className="service-action-editor"><summary><ButtonIcon button={value.open} fallback="open" />{t.open}</summary>
      <ButtonFields value={value.open} fallback="open" onChange={patch => update({ open: { ...value.open, ...patch } })} />
    </details>
    {value.actions.map(action => <details className="service-action-editor" key={action.id} open={newIDs.includes(action.id)}>
      <summary><ButtonIcon button={action} fallback="start" />{action.name || t.newAction}</summary>
      <label className="field">{t.actionName}<input required maxLength={100} value={action.name} onChange={event => updateAction(action.id, { name: event.target.value })} /></label>
      <ButtonFields value={action} fallback="start" onChange={patch => updateAction(action.id, patch)} />
      <ActionSteps steps={action.steps} onChange={steps => updateAction(action.id, { steps })} />
      <button type="button" className="button button-quiet danger-hover" onClick={() => update({ actions: value.actions.filter(item => item.id !== action.id) })}>{t.removeServiceAction}</button>
    </details>)}
    <button type="button" className="button button-secondary" disabled={value.actions.length >= 50} onClick={addAction}>+ {t.newAction}</button>
  </div>;
}
