// SPDX-License-Identifier: GPL-3.0-or-later
import SwiftUI

// Home's top: the status line under the greeting and the devices in the view chosen in Settings → Home view,
// Simple (cards) or Rings (bubbles around the "2 of 3 online" centre). The choices are in Core/HomeGlance.swift.
// Motion is gentle (the battery arcs draw in, the orbit turns slowly) and stops when iOS asks for reduced motion.

/// Where a tap on a device goes: its page (DevicePage).
struct DeviceRoute: Hashable {
    var id: String
}

/// The dot and the one line under the greeting.
struct HomeStatusLine: View {
    let status: HomeGlance.Status

    var body: some View {
        HStack(spacing: 8) {
            Circle().fill(color).frame(width: 8, height: 8)
            Text(status.text).font(.subheadline).foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .combine)
    }

    private var color: Color {
        switch status.tone {
        case .good: return .green
        case .warn: return .orange
        case .quiet: return .secondary
        }
    }
}

/// A device's icon inside its battery ring: the level as an arc (a full thin ring without a battery, dashed when
/// offline), and a bolt while charging.
struct BatteryRing: View {
    let device: Device
    let size: CGFloat
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var shown: Double = 0

    var body: some View {
        let ring = HomeGlance.ring(device)
        let line = max(3, size * 0.07)
        ZStack {
            if ring.tone == .offline && ring.thin {
                Circle().stroke(Color.secondary.opacity(0.5), style: StrokeStyle(lineWidth: 1.5, dash: [3, 4]))
            } else {
                Circle().stroke(tint(ring.tone).opacity(0.16), lineWidth: line)
                Circle()
                    .trim(from: 0, to: CGFloat(shown))
                    .stroke(tint(ring.tone), style: StrokeStyle(lineWidth: ring.thin ? line / 2 : line, lineCap: .round))
                    .rotationEffect(.degrees(-90))
            }
            Image(systemName: DeviceRow.icon(device.kind))
                .font(.system(size: size * 0.34))
                .foregroundStyle(HomeGlance.here(device) ? .primary : .secondary)
        }
        .padding(line / 2)
        .frame(width: size, height: size)
        .overlay(alignment: .bottomTrailing) {
            if HomeGlance.charging(device) {
                Image(systemName: "bolt.fill")
                    .font(.system(size: max(9, size * 0.18), weight: .bold))
                    .foregroundStyle(.white)
                    .padding(max(3, size * 0.06))
                    .background(Circle().fill(Color.green))
                    .offset(x: size * 0.04, y: size * 0.04)
            }
        }
        .onAppear { draw(ring.fraction, first: true) }
        .onChange(of: ring.fraction) { _, new in draw(new, first: false) }
        .accessibilityHidden(true)
    }

    private func draw(_ to: Double, first: Bool) {
        guard !reduceMotion else { shown = to; return }
        withAnimation(first ? .spring(response: 0.9, dampingFraction: 0.85).delay(0.12) : .easeInOut(duration: 0.5)) {
            shown = to
        }
    }

    func tint(_ t: HomeGlance.RingTone) -> Color {
        switch t {
        case .live: return .green
        case .warn: return .orange
        case .bad: return .red
        case .offline: return .secondary
        }
    }
}

/// Simple: two columns of cards (one with large text), each a ring, the name and one line.
struct SimpleGrid: View {
    let devices: [Device]
    let open: (Device) -> Void
    let more: () -> Void
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        let ov = HomeGlance.overflow(devices.count)
        let columns = Array(repeating: GridItem(.flexible(), spacing: 10), count: typeSize.isAccessibilitySize ? 1 : 2)
        LazyVGrid(columns: columns, spacing: 10) {
            ForEach(devices.prefix(ov.shown)) { d in
                Button { open(d) } label: { SimpleCard(device: d) }
                    .buttonStyle(.plain)
                    .accessibilityLabel(HomeGlance.describe(d))
                    .accessibilityHint("Opens \(d.name)")
            }
            if ov.more > 0 {
                Button(action: more) {
                    Text("+\(ov.more) more")
                        .font(.headline)
                        .frame(maxWidth: .infinity, minHeight: 64)
                        .padding(12)
                        .background(Color(.tertiarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 18))
                }
                .buttonStyle(.plain)
                .accessibilityLabel("\(ov.more) more devices")
                .accessibilityHint("Shows all devices")
            }
        }
    }
}

struct SimpleCard: View {
    let device: Device

    var body: some View {
        HStack(spacing: 12) {
            BatteryRing(device: device, size: 46)
            VStack(alignment: .leading, spacing: 2) {
                Text(device.name).font(.body.weight(.semibold)).lineLimit(1)
                Text(HomeGlance.line(device)).font(.footnote).foregroundStyle(lineColor).lineLimit(1)
            }
            Spacer(minLength: 0)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(.secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 18))
        .contentShape(RoundedRectangle(cornerRadius: 18))
    }

    private var lineColor: Color {
        if HomeGlance.charging(device) { return .green }
        switch HomeGlance.ring(device).tone {
        case .bad: return .red
        case .warn: return .orange
        default: return .secondary
        }
    }
}

/// Rings: the devices as bubbles on a slowly turning orbit around the online count. Falls back to Simple with
/// accessibility text sizes (HomeView decides).
struct RingsView: View {
    let devices: [Device]
    let centre: String
    let online: Double
    let open: (Device) -> Void
    let more: () -> Void
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var turn = false

    var body: some View {
        GeometryReader { geo in
            let side = min(geo.size.width, geo.size.height)
            let size = Double(side) - 32
            let ov = HomeGlance.ringOverflow(devices.count, size: size)
            let g = HomeGlance.geometry(size: size, slots: ov.slots)
            let pts = HomeGlance.ringPoints(ov.slots)
            let c = CGPoint(x: geo.size.width / 2, y: geo.size.height / 2)
            let r = CGFloat(g.radius)
            ZStack {
                Circle()
                    .stroke(Color.secondary.opacity(0.18), style: StrokeStyle(lineWidth: 1, dash: [2, 7]))
                    .frame(width: r * 2, height: r * 2)
                    .rotationEffect(.degrees(turn ? 360 : 0))
                    .position(c)
                    .accessibilityHidden(true)
                centreView(CGFloat(g.centre))
                    .position(c)
                ForEach(0..<ov.shown, id: \.self) { i in
                    bubble(devices[i], size: CGFloat(g.bubble))
                        .position(x: c.x + CGFloat(pts[i].x) * r, y: c.y + CGFloat(pts[i].y) * r)
                }
                if ov.more > 0, let last = pts.last {
                    moreBubble(ov.more, size: CGFloat(g.bubble))
                        .position(x: c.x + CGFloat(last.x) * r, y: c.y + CGFloat(last.y) * r)
                }
            }
        }
        .aspectRatio(1, contentMode: .fit)
        .onAppear {
            guard !reduceMotion else { return }
            withAnimation(.linear(duration: 120).repeatForever(autoreverses: false)) { turn = true }
        }
        .onChange(of: reduceMotion) { _, reduce in
            if reduce { withAnimation(nil) { turn = false } }
        }
    }

    private func centreView(_ d: CGFloat) -> some View {
        ZStack {
            Circle().fill(Color(.secondarySystemGroupedBackground))
            Circle().stroke(Color.green.opacity(0.16), lineWidth: 6).padding(3)
            Circle()
                .trim(from: 0, to: CGFloat(online))
                .stroke(Color.green, style: StrokeStyle(lineWidth: 6, lineCap: .round))
                .rotationEffect(.degrees(-90))
                .padding(3)
                .animation(reduceMotion ? nil : .easeInOut(duration: 0.6), value: online)
            VStack(spacing: 8) {
                Image(systemName: "circle.circle").font(.title2).foregroundStyle(.secondary)
                Text(centre)
                    .font(.headline)
                    .multilineTextAlignment(.center)
                    .minimumScaleFactor(0.7)
                    .padding(.horizontal, 12)
            }
        }
        .frame(width: d, height: d)
        .accessibilityElement(children: .combine)
    }

    private func bubble(_ d: Device, size: CGFloat) -> some View {
        Button { open(d) } label: {
            VStack(spacing: 2) {
                BatteryRing(device: d, size: size)
                Text(d.name)
                    .font(.caption.weight(.semibold))
                    .lineLimit(1)
                    .frame(width: size + 24, height: CGFloat(HomeGlance.label))
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(HomeGlance.describe(d))
        .accessibilityHint("Opens \(d.name)")
    }

    private func moreBubble(_ n: Int, size: CGFloat) -> some View {
        Button(action: more) {
            VStack(spacing: 2) {
                Text("+\(n)")
                    .font(.headline.monospacedDigit())
                    .frame(width: size, height: size)
                    .background(Circle().fill(Color(.tertiarySystemGroupedBackground)))
                Color.clear.frame(height: CGFloat(HomeGlance.label))
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel("\(n) more devices")
        .accessibilityHint("Shows all devices")
    }
}
