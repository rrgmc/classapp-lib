package com.rrgmc.classapp;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertThrows;

import java.util.List;
import okhttp3.mockwebserver.MockResponse;
import okhttp3.mockwebserver.MockWebServer;
import org.junit.Test;

/** The library must be usable from Java: this has to compile as Java code would be written. */
public class JavaUsageTest {
    @Test
    public void blockingClient() throws Exception {
        try (MockWebServer server = new MockWebServer()) {
            server.enqueue(new MockResponse().setBody(
                "{\"data\":{\"node\":{\"messages\":{\"nodes\":[{\"id\":1,\"summary\":\"Hi\"}]}}}}"));
            server.enqueue(new MockResponse().setResponseCode(401));
            ClassAppClient client = new ClassAppClient(
                "tok-test", ClassAppClient.getDefaultHttpClient(), server.url("/graphql").toString());
            BlockingClassAppClient classApp = new BlockingClassAppClient(client);

            List<Message> messages = classApp.messagesPage(7).getMessages();
            assertEquals("Hi", messages.get(0).getSummary());

            boolean expired = false;
            try {
                classApp.setMessagesStatus(7, List.of(1L), MessageStatus.READ);
            } catch (UnauthorizedException e) {
                expired = true;
            } catch (ClassAppException e) {
                throw new AssertionError(e);
            }
            assertEquals(true, expired);
        }
    }

    @Test
    public void contact() {
        assertEquals("ana@example.com", Contact.parse("ana@example.com").getEmail());
        assertThrows(IllegalArgumentException.class, () -> new Contact());
    }
}
