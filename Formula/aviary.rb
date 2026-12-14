# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.184'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.184/aviary_v1.0.184_darwin_arm64.tar.gz'
      sha256 'e87e5a66b62f3bd8aa15779f16b6a87359ccb2a5e4f881e642ad5ced3016434a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.184/aviary_v1.0.184_darwin_amd64.tar.gz'
      sha256 'd94d2c01d9ee11fe27fbe0624d4d300c47d465284380a49bea17de65db44a264'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.184/aviary_v1.0.184_linux_arm64.tar.gz'
      sha256 'e77ca0f4aa52eb2fa2d929fd7d4c3b1b50c1765044de39588083a7288d11ca35'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.184/aviary_v1.0.184_linux_amd64.tar.gz'
      sha256 'b5affc708c39aff4c5e08c9b1be92cf758651848589e041c6933bfddf63acf8c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
