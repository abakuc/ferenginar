// Gooey computes the module map in terminal cells. The host paints those cells.
const gooey = @import("gooey");
const layout = gooey.internals.layout;
const Axis = layout.SizingAxis;
const Engine = layout.LayoutEngine;
const capacity = layout.engine.LayoutCapacity.fromLimits(&gooey.ResourceLimits.small);

fn leaf(engine: *Engine, height: layout.SizingAxis) !u32 {
    const id = engine.elements.len();
    try engine.openElement(.{ .layout = .{ .sizing = .{ .width = Axis.grow(), .height = height } } });
    engine.closeElement();
    return id;
}

fn arrange(width: u16, height: u16, journal: bool, out: *[7][4]u16) !void {
    var engine = try Engine.init(&capacity);
    defer engine.deinit();
    engine.beginFrame(@floatFromInt(width), @floatFromInt(height));
    try engine.openElement(.{ .layout = .{ .sizing = layout.Sizing.fill(), .layout_direction = .top_to_bottom } });
    const title = try leaf(&engine, Axis.fixed(1));
    const path = try leaf(&engine, Axis.fixed(2));
    const main = try leaf(&engine, Axis.grow());
    const wide = !journal and width >= 156;
    const split = wide or (!journal and height >= 34);
    try engine.openElement(.{ .layout = .{
        .layout_direction = if (wide) .left_to_right else .top_to_bottom,
        .sizing = .{ .width = Axis.grow(), .height = Axis.fixed(if (split and !wide) 20 else 10) },
    } });
    const detail = try leaf(&engine, Axis.fixed(10));
    const extra = if (split) try leaf(&engine, Axis.fixed(10)) else 0;
    engine.closeElement();
    const keys = try leaf(&engine, Axis.fixed(1));
    const status = try leaf(&engine, Axis.fixed(1));
    engine.closeElement();
    try engine.endFrame();
    for ([_]u32{ title, path, main, detail, keys, status, extra }, out) |id, *rect| {
        if (id == 0) {
            rect.* = @splat(0);
            continue;
        }
        const b = engine.elements.getConst(id).computed.bounding_box;
        rect.* = .{ @intFromFloat(b.x), @intFromFloat(b.y), @intFromFloat(b.width), @intFromFloat(b.height) };
    }
}

export fn market_layout(width: u16, height: u16, journal: bool, out: *[7][4]u16) bool {
    arrange(width, height, journal, out) catch return false;
    return true;
}
