import { describe, expect, it } from "vitest";
import { stackServiceState } from "./stackServices";

// The shared collapse behind StackView's overall chip, the dashboard
// grid's group label and each service row. When nothing is running the
// label must name the real state — a stack stuck in `created` is not
// "stopped" — with created > restarting > paused > exited/dead.
const c = (state) => ({ state });

describe("stackServiceState", () => {
  it("is running when every container is running", () => {
    expect(stackServiceState([c("running"), c("running")])).toBe("running");
  });

  it("is partial when some but not all are running", () => {
    expect(stackServiceState([c("running"), c("exited")])).toBe("partial");
    expect(stackServiceState([c("running"), c("created")])).toBe("partial");
  });

  it("is created when every container is created", () => {
    expect(stackServiceState([c("created"), c("created")])).toBe("created");
  });

  it("ranks created above exited in a mix", () => {
    expect(stackServiceState([c("created"), c("exited")])).toBe("created");
    expect(stackServiceState([c("exited"), c("created")])).toBe("created");
  });

  it("ranks restarting above paused and exited", () => {
    expect(stackServiceState([c("restarting"), c("exited")])).toBe("restarting");
    expect(stackServiceState([c("paused"), c("restarting")])).toBe("restarting");
  });

  it("ranks paused above exited", () => {
    expect(stackServiceState([c("paused"), c("exited")])).toBe("paused");
  });

  it("is exited when every container has exited or died", () => {
    expect(stackServiceState([c("exited"), c("exited")])).toBe("exited");
    expect(stackServiceState([c("dead")])).toBe("exited");
    expect(stackServiceState([c("exited"), c("dead")])).toBe("exited");
  });

  it("is stopped for an empty list and for unknown states", () => {
    expect(stackServiceState([])).toBe("stopped");
    expect(stackServiceState()).toBe("stopped");
    expect(stackServiceState([c("something-else")])).toBe("stopped");
  });
});
