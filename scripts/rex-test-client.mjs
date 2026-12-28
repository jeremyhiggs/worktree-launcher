import assert from 'node:assert/strict';
import { on, once } from 'node:events';
import { request } from 'node:http';

export async function withRexTestClient(socketPath, run, relay, platform = process.platform, perform) {
  const ws = new WebSocket('ws://rex/api/control', {
    protocols: ['rex.control.v1'],
    dispatcher: {
      dispatch({ path, headers, upgrade }, handler) {
        const req = request({ socketPath, path, headers: { ...headers, Connection: 'Upgrade', Upgrade: upgrade } });
        handler.onConnect((error) => req.destroy(error));
        req.on('upgrade', (res, socket, head) => {
          if (head.length) socket.unshift(head);
          handler.onUpgrade(res.statusCode, res.rawHeaders, socket);
        });
        req.on('response', (res) => {
          res.resume();
          handler.onError(new Error(`Rex control upgrade failed with HTTP ${res.statusCode}`));
        });
        req.on('error', (error) => handler.onError(error));
        req.end();
        return true;
      },
    },
  });
  const signal = AbortSignal.timeout(60000);
  const messages = on(ws, 'message', { signal });
  const send = (message) => ws.send(JSON.stringify(message));
  let sequence = 0;
  function requestCall(method, payload) {
    const id = String(++sequence);
    send({ type: 'request', id, method, payload });
    return id;
  }
  async function receive(matches, handlePerform = false) {
    for (;;) {
      const { value, done } = await messages.next();
      if (done) throw new Error('The Rex control connection closed.');
      const message = JSON.parse(value[0].data);
      if (relay && message.payload?.type === 'client_call_requested') {
        const event = message.payload.payload;
        requestCall('client.reply', { call_id: event.call_id, result: await relay(event) });
      }
      if (handlePerform && perform && message.payload?.type === 'client_perform_requested') {
        const event = message.payload.payload;
        requestCall('client.reply', { call_id: event.call_id, ...(await perform(event)) });
      }
      if (matches(message)) return message;
    }
  }
  async function call(method, payload) {
    const id = requestCall(method, payload);
    const reply = await receive((message) => message.id === id, method === 'client.action');
    assert.ok(!reply.error, JSON.stringify(reply.error));
    return reply.payload;
  }
  async function nextSelection(action = 'session.select') {
    const event = await receive((message) => message.payload?.type === 'client_perform_requested');
    assert.equal(event.payload.payload.action, action);
    return event.payload.payload;
  }
  try {
    await once(ws, 'open', { signal });
    send({
      type: 'hello',
      api_revision: 65,
      client: { kind: 'app', platform, name: 'Worktree Launcher smoke test', version: '1' },
    });
    await receive((message) => message.type === 'welcome');
    return await run(call, nextSelection);
  } finally {
    await messages.return();
    ws.close();
  }
}
