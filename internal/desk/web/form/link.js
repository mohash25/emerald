import { searchLink } from "../api.js";
import { recordURL } from "../workspace/navigation.js";

export function showLink(container, field, value) {
  const link = document.createElement("a");
  link.href = recordURL(field.options, value);
  link.textContent = value;
  container.append(link);
}

export function bindLinkSearch(doctype, field, input) {
  const choices = document.createElement("div");
  choices.className = "link-choices";
  choices.hidden = true;
  const message = document.createElement("small");
  message.setAttribute("role", "status");
  const list = document.createElement("div");
  choices.append(message, list);
  input.closest("label").after(choices);
  input.autocomplete = "off";
  let pending;
  let delay;

  const close = () => {
    clearTimeout(delay);
    pending?.abort();
    choices.hidden = true;
  };

  const queue = () => {
    close();
    delay = setTimeout(async () => {
      const request = new AbortController();
      pending = request;
      try {
        const matches = await searchLink(doctype, field, input.value, request.signal);
        if (request.signal.aborted) return;
        message.textContent = matches.length ? "" : "No matching records";
        list.replaceChildren();
        for (const { value, label, description } of matches) {
          const button = document.createElement("button");
          button.type = "button";
          button.className = "secondary";
          button.textContent = description ? label + " · " + description : label;
          button.addEventListener("click", () => {
            input.focus();
            input.value = value;
            input.dispatchEvent(new Event("input", { bubbles: true }));
            close();
          });
          list.append(button);
        }
        choices.hidden = false;
      } catch (error) {
        if (request.signal.aborted) return;
        list.replaceChildren();
        message.textContent = error.message;
        choices.hidden = false;
      }
    }, 150);
  };
  input.addEventListener("focus", queue);
  input.addEventListener("input", queue);
  input.addEventListener("keydown", event => {
    if (event.key === "Escape") close();
    if (event.key === "ArrowDown" && !choices.hidden && list.firstElementChild) {
      event.preventDefault();
      list.firstElementChild.focus();
    }
  });
  const closeWhenLeaving = ({ relatedTarget }) => {
    if (relatedTarget !== input && !choices.contains(relatedTarget)) close();
  };
  input.addEventListener("focusout", closeWhenLeaving);
  choices.addEventListener("focusout", closeWhenLeaving);
}
