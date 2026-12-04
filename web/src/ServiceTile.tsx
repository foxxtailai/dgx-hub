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
  onEdit: () => void; onDelete: () => void; onConfirmOpen: () => void; onAction: (action: ServiceAction) => void;
}

export function ServiceTile({ service, node, token, activity, online, busy, onEdit, onDelete, onConfirmOpen, onAction }: TileProps) {
  const settings = settingsFor(service.settings);
  const status = settings.check_command ? activity || 'pending' : 'disabled';
  const host = service.remote_host.includes(':') && !service.remote_host.startsWith('[') ? `[${service.remote_host}]` : service.remote_host;
  const address = `${service.scheme}://${host}:${service.remote_port}${service.path || '/'}`;
  const openLabel = `${t.open} ${service.name}`;
  const openIcon = <ButtonIcon button={settings.open} fallback="open" />;
  return <article className="service-tile" aria-label={service.name}>
    <div className="service-tile-body">
      <div className="service-tile-heading"><h3>{service.name}</h3><span className={`activity activity-${status}`}><i />{t.activity[status]}</span></div>
      <div className="service-tile-address"><NodeName node={node} fallback={node ? undefined : t.unknownNode} /><code title={address}>{address}</code></div>
      <div className="tile-buttons">
        {!settings.open.hidden && (token && !settings.open.confirm_before_run
          ? <a className="icon-button" href={openURL(service, token)} target="_blank" rel="noopener noreferrer" title={openLabel} aria-label={openLabel}>{openIcon}</a>
          : <button className="icon-button" disabled={!token} onClick={onConfirmOpen} title={openLabel} aria-label={openLabel}>{openIcon}</button>)}
        <button className="icon-button" title={t.edit} aria-label={`${t.edit} ${service.name}`} onClick={onEdit}><Icon name="edit" size={16} /></button>
        {settings.actions.filter(action => !action.hidden).map(action => <button key={action.id} className="icon-button" disabled={!online || busy} title={online ? action.name : t.offlineAction} aria-label={action.name} onClick={() => onAction(action)}><ButtonIcon button={action} fallback="start" /></button>)}
        <button className="icon-button danger-hover tile-delete" title={t.remove} aria-label={`${t.remove} ${service.name}`} onClick={onDelete}><Icon name="trash" size={15} /></button>
      </div>
    </div>
    <div className="service-tile-art">{settings.icon ? <img alt="" src={svgURL(settings.icon)} /> : <Icon name="server" size={32} />}</div>
  </article>;
}
