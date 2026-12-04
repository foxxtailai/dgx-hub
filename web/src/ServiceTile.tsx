import { Icon } from './Icon';
import { NodeName } from './NodeName';
import { ButtonIcon, settingsFor, svgURL } from './ServiceSettings';
import { t } from './strings';
import type { Activity, Node, Service, ServiceAction } from './types';

export function openURL(service: Service, token: string) {
  return `/services/${encodeURIComponent(service.id)}/open?token=${encodeURIComponent(token)}`;
}

interface TileProps {
  service: Service; node?: Node; token?: string; activity?: Activity; online: boolean; busy: boolean;
  onEdit: () => void; onConfirmOpen: () => void; onAction: (action: ServiceAction) => void;
}

export function ServiceTile({ service, node, token, activity, online, busy, onEdit, onConfirmOpen, onAction }: TileProps) {
  const settings = settingsFor(service.settings);
  const status = settings.check_command ? activity || 'pending' : 'disabled';
  const openLabel = `${t.open} ${service.name}`;
  const openIcon = <ButtonIcon button={settings.open} fallback="open" />;
  return <article className="service-tile" aria-label={service.name}>
    <div className="service-tile-settings">
      <button className="icon-button" title={t.edit} aria-label={`${t.edit} ${service.name}`} onClick={onEdit}><Icon name="edit" size={16} /></button>
    </div>
    <div className="service-tile-body">
      <h3>{service.name}</h3>
      <div className="tile-buttons">
        {!settings.open.hidden && (token && !settings.open.confirm_before_run
          ? <a className="icon-button" href={openURL(service, token)} target="_blank" rel="noopener noreferrer" title={openLabel} aria-label={openLabel}>{openIcon}</a>
          : <button className="icon-button" disabled={!token} onClick={onConfirmOpen} title={openLabel} aria-label={openLabel}>{openIcon}</button>)}
        {settings.actions.filter(action => !action.hidden).map(action => <button key={action.id} className="icon-button" disabled={!online || busy} title={online ? action.name : t.offlineAction} aria-label={action.name} onClick={() => onAction(action)}><ButtonIcon button={action} fallback="start" /></button>)}
      </div>
    </div>
    <div className="service-tile-art">
      <span className={`activity activity-${status}`} role="img" aria-label={t.activity[status]} title={t.activity[status]} />
      {settings.icon ? <img alt="" src={svgURL(settings.icon)} /> : <Icon name="server" size={32} />}
      <span className="service-tile-node"><NodeName node={node} fallback={node ? undefined : t.unknownNode} /></span>
    </div>
  </article>;
}
