import { t } from './strings';
import type { ActionStep } from './types';

export const freshStep = (): ActionStep => ({ name: '', command: '', timeout_seconds: 60, on_error: 'stop' });

export function ActionSteps({ steps, onChange }: { steps: ActionStep[]; onChange: (steps: ActionStep[]) => void }) {
  function changeStep(index: number, patch: Partial<ActionStep>) {
    onChange(steps.map((step, i) => i === index ? { ...step, ...patch } : step));
  }
  function moveStep(index: number, offset: number) {
    const next = [...steps];
    [next[index], next[index + offset]] = [next[index + offset], next[index]];
    onChange(next);
  }
  return <>
      <div className="action-section-heading"><h3>{t.actionSteps}</h3><span>{steps.length}/50</span></div>
      <p className="hint action-context-note">{t.independentSteps}</p>
      <div className="action-steps">{steps.map((step, index) => <section className="action-step-editor" key={index} aria-label={`${t.step} ${index + 1}`}>
        <div className="action-step-toolbar"><strong>{t.step} {index + 1}</strong><div><button type="button" className="icon-button" disabled={index === 0} title={t.moveUp} aria-label={`${t.moveUp} ${t.step} ${index + 1}`} onClick={() => moveStep(index, -1)}>↑</button><button type="button" className="icon-button" disabled={index === steps.length - 1} title={t.moveDown} aria-label={`${t.moveDown} ${t.step} ${index + 1}`} onClick={() => moveStep(index, 1)}>↓</button><button type="button" className="icon-button danger-hover" disabled={steps.length === 1} title={t.removeStep} aria-label={`${t.removeStep} ${index + 1}`} onClick={() => onChange(steps.filter((_, i) => i !== index))}>×</button></div></div>
        <label className="field">{t.stepName}<span className="optional">{t.optional}</span><input maxLength={100} value={step.name} onChange={event => changeStep(index, { name: event.target.value })} /></label>
        <label className="field">{t.commandLabel}<textarea required className="action-command-input" rows={3} maxLength={16384} spellCheck={false} autoCapitalize="none" value={step.command} onChange={event => changeStep(index, { command: event.target.value })} /></label>
        <div className="form-row"><label className="field action-timeout">{t.timeoutSeconds}<input required type="number" min={1} max={86400} step={1} value={Number.isNaN(step.timeout_seconds) ? '' : step.timeout_seconds} onChange={event => changeStep(index, { timeout_seconds: event.target.value === '' ? Number.NaN : Number(event.target.value) })} /></label><label className="field grow">{t.onError}<select value={step.on_error} onChange={event => changeStep(index, { on_error: event.target.value as ActionStep['on_error'] })}><option value="stop">{t.stopSequence}</option><option value="continue">{t.continueSequence}</option></select></label></div>
      </section>)}</div>
      <button type="button" className="button button-secondary" disabled={steps.length >= 50} onClick={() => onChange([...steps, freshStep()])}>+ {t.addStep}</button>
  </>;
}
