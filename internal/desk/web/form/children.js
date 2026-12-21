import { bindLinkSearch, showLink } from "./link.js";
import { changedInput, displayValue, fieldInput, fieldLabel, recordBody } from "./controls.js";

// Create an action button that stays outside the parent form's submit path.
function action(label, handler) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "secondary";
  button.textContent = label;
  button.addEventListener("click", handler);
  return button;
}

// Edit child rows in their displayed order and track changes for the parent save.
export function editChildTable(container, field, fields, stored, writeLevels) {
  const table = document.createElement("fieldset");
  table.className = "draft-field";
  const heading = document.createElement("legend");
  heading.textContent = fieldLabel(field);
  const entries = document.createElement("div");
  entries.className = "child-rows";
  const initial = stored.map(row => row.name);
  const rows = [];

  // Render the child row elements in their current order.
  function draw() {
    rows.forEach((row, index) => {
      row.label.textContent = "Row " + (index + 1);
      row.up.disabled = index === 0;
      row.down.disabled = index === rows.length - 1;
    });
    entries.replaceChildren(...rows.map(row => row.element));
  }

  // Create editable controls and row actions for a stored or new child.
  function addRow(record) {
    const element = document.createElement("fieldset");
    element.className = "draft-field";
    const label = document.createElement("legend");
    const cells = document.createElement("div");
    cells.className = "field-grid";
    const row = { name: record?.name, element, label, inputs: [] };
    for (const child of fields) {
      const input = fieldInput(child, cells, record, writeLevels);
      if (!input) continue;
      row.inputs.push(input);
      if (child.fieldtype === "Link") bindLinkSearch(field.options, child, input.input);
    }
    // Move this row within the collection while keeping its values.
    function move(step) {
      const index = rows.indexOf(row);
      const target = index + step;
      [rows[index], rows[target]] = [rows[target], rows[index]];
      draw();
      const next = step < 0 ? row.up : row.down;
      if (next.disabled) (step < 0 ? row.down : row.up).focus();
      else next.focus();
    }
    row.up = action("Move up", () => move(-1));
    row.down = action("Move down", () => move(1));
    const remove = action("Remove row", () => {
      rows.splice(rows.indexOf(row), 1);
      draw();
      add.focus();
    });
    const actions = document.createElement("div");
    actions.className = "field-actions";
    actions.append(row.up, row.down, remove);
    element.append(label, cells, actions);
    rows.push(row);
    return row;
  }

  const add = action("Add row", () => {
    const row = addRow();
    draw();
    row.inputs[0]?.input.focus();
  });
  stored.forEach(addRow);
  draw();
  table.append(heading, entries, add);
  container.append(table);
  return {
    // Adding, removing or reordering rows also changes the parent payload.
    changed: () => rows.length !== initial.length ||
      rows.some((row, i) => row.name !== initial[i] || row.inputs.some(changedInput)),
    // Keep existing names so the server can distinguish edits from inserts.
    entry: () => {
      const payload = rows.map(row => row.name
        ? recordBody(row.inputs, {}, ['"name":' + JSON.stringify(row.name)])
        : recordBody(row.inputs));
      return JSON.stringify(field.fieldname) + ":[" + payload.join(",") + "]";
    },
  };
}

// Render the readable child rows returned with the parent document.
export function showChildTable(container, fields, rows) {
  if (!rows.length) {
    container.textContent = "—";
    return;
  }
  const visible = fields.filter(field => !field.hidden && rows.some(row => Object.hasOwn(row, field.fieldname)));
  const table = document.createElement("table");
  table.className = "record-table";
  const header = table.createTHead().insertRow();
  for (const field of visible) {
    const column = document.createElement("th");
    column.scope = "col";
    column.textContent = fieldLabel(field);
    header.append(column);
  }
  const body = table.createTBody();
  for (const row of rows) {
    const line = body.insertRow();
    for (const field of visible) {
      const cell = line.insertCell();
      const value = row[field.fieldname];
      if (field.fieldtype === "Link" && value) showLink(cell, field, value);
      else cell.textContent = displayValue(field, value);
    }
  }
  container.append(table);
}
