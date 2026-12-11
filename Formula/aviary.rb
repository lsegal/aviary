# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.161'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.161/aviary_v1.0.161_darwin_arm64.tar.gz'
      sha256 'b40a21340babbdc749a4aae73907e0909eb257543dd8d885a2a9da74204e9465'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.161/aviary_v1.0.161_darwin_amd64.tar.gz'
      sha256 'aad8c0928ea21fedfd5782d9158828ef41c98cc9d606f2e00938adf8fd54d18f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.161/aviary_v1.0.161_linux_arm64.tar.gz'
      sha256 'c3c7b4344a82a4c4b55bd848f7d6eb6c953614845b156e987cb592dbf0d4fd9c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.161/aviary_v1.0.161_linux_amd64.tar.gz'
      sha256 'a41c441cbc51cc8e8805f68e6b1f28afba1744f2da9e0e74bb817645461de281'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
