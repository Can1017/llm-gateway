package com.arkgateway.admin.gateway;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;

public final class CapabilityHashRingPreview {

    public static final int DEFAULT_VNODE_COUNT = 150;

    private CapabilityHashRingPreview() {
    }

    public record ChannelWeight(Long channelId, int weight) {
    }

    public record Distribution(
            Long channelId,
            int weight,
            int vnodeCount,
            double ringSharePercent
    ) {
    }

    public static List<Distribution> compute(List<ChannelWeight> channels) {
        if (channels == null || channels.isEmpty()) {
            return List.of();
        }

        int totalVnodes = 0;
        List<Distribution> distributions = new ArrayList<>(channels.size());
        for (ChannelWeight channel : channels) {
            int weight = normalizeWeight(channel.weight());
            int vnodeCount = scaledVnodeCount(weight, DEFAULT_VNODE_COUNT);
            totalVnodes += vnodeCount;
            distributions.add(new Distribution(channel.channelId(), weight, vnodeCount, 0));
        }

        if (totalVnodes <= 0) {
            return distributions;
        }

        List<Distribution> result = new ArrayList<>(distributions.size());
        for (Distribution item : distributions) {
            double share = item.vnodeCount() * 100.0 / totalVnodes;
            result.add(new Distribution(item.channelId(), item.weight(), item.vnodeCount(), share));
        }
        result.sort(Comparator.comparing(Distribution::ringSharePercent).reversed());
        return result;
    }

    private static int normalizeWeight(int weight) {
        return weight <= 0 ? 1 : weight;
    }

    private static int scaledVnodeCount(int weight, int baseVnodeCount) {
        int count = baseVnodeCount * weight / 10;
        return count < 1 ? 1 : count;
    }
}
