import {useLayoutEffect, useRef} from "react";
import {useBrowserInventory} from "./useBrowserInventory.ts";

export function BrowserInventory({csrf}: {csrf: string}) {
  const root = useRef<HTMLElement>(null);
  const cancel = useRef<HTMLButtonElement>(null);
  const refresh = useRef<HTMLButtonElement>(null);
  const view = useBrowserInventory(root, csrf);
  useLayoutEffect(() => {
    if (!root.current?.isConnected || view.busy || view.accessEnded) return;
    if (view.focus === "cancel" && view.selected) cancel.current?.focus();
    if (view.focus === "refresh") refresh.current?.focus();
  }, [view.focus, view.selected, view.busy, view.accessEnded]);
  const disabled = view.busy || view.accessEnded;
  const selected = view.selected;
  return <section ref={root} className="browser-inventory" data-browser-inventory="" aria-label="Signed-in browsers" aria-busy={view.busy}>
    <div className="browser-inventory-heading"><h4>Signed-in browsers</h4><button ref={refresh} className="button quiet" type="button" data-browser-refresh="" disabled={disabled} onClick={view.refresh}>Refresh</button></div>
    <p className="fine">Every browser that can open this Snow. Sign one out to remove its access; running agents are not affected.</p>
    <input type="hidden" data-browser-csrf="" value={csrf} readOnly />
    <p className="fine" data-browser-status="" role="status" aria-live="polite">{view.status}</p>
    <ul className="settings-rows browser-inventory-list" data-browser-list="">
      {view.browsers.map(browser => <li key={browser.id} data-browser-id={browser.id} className="setting-row">
        <div className="setting-label">
          <span><strong>{browser.label}</strong>{browser.current ? " · this browser" : ""}</span>
          <small>{`Last active ${new Date(browser.last_used).toLocaleString()} · id ${browser.id.slice(-8)}`}</small>
        </div>
        <div className="setting-control"><button type="button" className="button quiet danger" disabled={disabled || !view.ready} onClick={() => view.select(browser)}
          aria-label={`Sign out ${browser.label}, id ${browser.id.slice(-8)}${browser.current ? ", this browser" : ""}`}>Sign out</button></div>
      </li>)}
    </ul>
    <div className="browser-revoke-confirm" data-browser-confirm="" hidden={!selected}>
      <p data-browser-confirm-description="">{selected && `Sign out ${selected.label} (id ${selected.id.slice(-8)})? ${selected.current ? "This is the browser you are using now; you will be taken to the pairing page." : "It will need to pair again to get back in."}`}</p>
      <div className="browser-inventory-actions">
        <button ref={cancel} className="button" type="button" data-browser-cancel="" disabled={disabled} onClick={view.cancel}>Cancel</button>
        <button className="button danger" type="button" data-browser-revoke="" disabled={disabled || !selected || !view.ready} onClick={view.revoke}>Sign out</button>
      </div>
    </div>
    {view.accessEnded && <p><a className="button" href="/login">Pair this browser again</a></p>}
    <noscript><p>Enable JavaScript to list and sign out individual browsers. Sign out and Sign out all below still work.</p></noscript>
  </section>;
}
