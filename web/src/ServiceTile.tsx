import { useState } from 'react';
import { Icon } from './Icon';
import { NodeName } from './NodeName';
import { ButtonIcon, settingsFor, svgURL } from './ServiceSettings';
import { t } from './strings';
import type { Activity, Node, Service, ServiceAction } from './types';

function openURL(service: Service, token: string) {
  return `/services/${encodeURIComponent(service.id)}/open?token=${encodeURIComponent(token)}`;
}

interface TileProps {
  service: Service; node?: Node; token?: string; activity?: Activity; online: boolean; busy: boolean;
  onEdit: () => void; onAction: (action: ServiceAction, confirmed: boolean) => void;
}

export function ServiceTile({ service, node, token, activity, online, busy, onEdit, onAction }: TileProps) {
  const [confirmID, setConfirmID] = useState<string>();
  const settings = settingsFor(service.settings);
  const status = settings.check_command ? activity || 'pending' : 'disabled';
  const openLabel = `${t.open} ${service.name}`;
  const visibleActions = settings.actions.filter(action => !action.hidden);
  const confirmingOpen = confirmID === 'open' && token && !settings.open.hidden && settings.open.confirm_before_run;
  const confirmingAction = visibleActions.find(action => action.id === confirmID && action.confirm_before_run);
  const openIcon = <ButtonIcon button={settings.open} fallback="open" />;
  return <article className="service-tile" aria-label={service.name}>
    <header className="service-tile-header">
      <button className="icon-button service-tile-settings" title={t.edit} aria-label={`${t.edit} ${service.name}`} onClick={onEdit}><Icon name="settings" size={16} /></button>
      <div className="service-tile-identity">
        <div className="service-tile-title">
          <h3>{service.name}</h3>
          <span className={`activity activity-${status}`} role="img" aria-label={t.activity[status]} title={t.activity[status]} />
        </div>
        <div className="service-tile-node"><NodeName node={node} fallback={node ? undefined : t.unknownNode} /></div>
      </div>
      <div className="service-tile-art">
        {settings.icon ? <img alt="" src={svgURL(settings.icon)} /> : <Icon name="server" size={28} />}
      </div>
    </header>
    {(!settings.open.hidden || visibleActions.length > 0) && <div className="service-tile-actions">
      <div className="tile-buttons">
        {!settings.open.hidden && (token && !settings.open.confirm_before_run
          ? <a className="button tile-open" href={openURL(service, token)} target="_blank" rel="noopener noreferrer" title={openLabel} aria-label={openLabel}>{openIcon}{t.open}</a>
          : <button className="button tile-open" disabled={!token} onClick={() => setConfirmID(confirmID === 'open' ? undefined : 'open')} title={openLabel} aria-label={openLabel}>{openIcon}{t.open}</button>)}
        {visibleActions.map(action => <button key={action.id} className="icon-button" disabled={!online || busy} title={!online ? t.offlineAction : busy ? t.nodeActionBusy : action.name} aria-label={action.name} onClick={() => {
          if (action.confirm_before_run) {
            setConfirmID(confirmID === action.id ? undefined : action.id);
          } else {
            setConfirmID(undefined);
            onAction(action, false);
          }
        }}><ButtonIcon button={action} fallback="start" /></button>)}
      </div>
      {confirmingOpen && <div className="tile-confirmation">
        <p>{t.openConfirm}</p>
        <button type="button" className="button button-quiet" onClick={() => setConfirmID(undefined)}>{t.cancel}</button>
        <a className="button button-primary" href={openURL(service, token) + '&confirmed=1'} target="_blank" rel="noopener noreferrer" onClick={() => setConfirmID(undefined)}>{t.open}</a>
      </div>}
      {confirmingAction && <div className="tile-confirmation">
        <p>{t.confirmRun}</p>
        <details><summary>{confirmingAction.name}</summary>
          <ol className="action-confirm-steps">{confirmingAction.steps.map((step, index) => <li key={index}><pre className="action-command-preview">{step.command}</pre></li>)}</ol>
        </details>
        <button type="button" className="button button-quiet" onClick={() => setConfirmID(undefined)}>{t.cancel}</button>
        <button type="button" className="button button-primary" disabled={!online || busy} onClick={() => {
          setConfirmID(undefined);
          onAction(confirmingAction, true);
        }}>{t.run}</button>
      </div>}
    </div>}
  </article>;
}
