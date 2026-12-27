# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.338'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.338/aviary_v1.0.338_darwin_arm64.tar.gz'
      sha256 '8ee0e12ad0889e8b0010757c3710ed377babe9d520ea5f5cc9369611cc14c671'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.338/aviary_v1.0.338_darwin_amd64.tar.gz'
      sha256 'e4e8b026187ff9789de6f47073a7a01d6f1264a33c0d7e52e89d373eefdfa4f4'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.338/aviary_v1.0.338_linux_arm64.tar.gz'
      sha256 '691935a4fd9e0b32131b0a7d1e8947704d7e1109de93cc9e4ecb8293c98ed79a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.338/aviary_v1.0.338_linux_amd64.tar.gz'
      sha256 '3aa7eca54b3779028ea3229c29bc3c542beb2c5a7b928f523d7ca8b5937aa11e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
