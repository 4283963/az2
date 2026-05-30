package com.customs.gateway.service;

import com.customs.gateway.dto.CustomsSubmissionRequest;
import com.customs.gateway.dto.CustomsSubmissionResponse;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;

import java.time.Instant;
import java.util.Random;
import java.util.UUID;

@Service
public class MockCustomsService {
    private static final Logger logger = LoggerFactory.getLogger(MockCustomsService.class);

    @Value("${customs.mock.delay-ms:500}")
    private long mockDelayMs;

    @Value("${customs.mock.success-rate:0.95}")
    private double successRate;

    private final Random random = new Random();

    public CustomsSubmissionResponse submitToCustoms(CustomsSubmissionRequest request) {
        logger.info("Mock customs submission: declarationNo={}", request.getDeclarationNo());

        try {
            Thread.sleep(mockDelayMs);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }

        boolean success = random.nextDouble() < successRate;
        String submissionId = UUID.randomUUID().toString();
        String customsReceiptNo = generateCustomsReceiptNo(request.getCustomsPort());

        if (success) {
            logger.info("Mock customs submission SUCCESS: declarationNo={}, receiptNo={}",
                    request.getDeclarationNo(), customsReceiptNo);
            return CustomsSubmissionResponse.builder()
                    .success(true)
                    .submissionId(submissionId)
                    .customsReceiptNo(customsReceiptNo)
                    .message("海关系统已受理申报")
                    .submittedAt(Instant.now().toString())
                    .build();
        } else {
            logger.warn("Mock customs submission FAILED: declarationNo={}", request.getDeclarationNo());
            return CustomsSubmissionResponse.builder()
                    .success(false)
                    .submissionId(submissionId)
                    .message("海关系统校验失败：商品信息不完整")
                    .submittedAt(Instant.now().toString())
                    .build();
        }
    }

    private String generateCustomsReceiptNo(String customsPort) {
        String portCode = customsPort.length() >= 4 ? customsPort.substring(0, 4) : "CUST";
        String timestamp = String.valueOf(System.currentTimeMillis());
        String random = String.format("%04d", this.random.nextInt(10000));
        return portCode + timestamp + random;
    }
}
