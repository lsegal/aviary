# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.279'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.279/aviary_v1.0.279_darwin_arm64.tar.gz'
      sha256 '50f16a09698e29148893c1eaab19607ea7085cc45398ce7f3c5c0c5837dfed53'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.279/aviary_v1.0.279_darwin_amd64.tar.gz'
      sha256 '76464ff2eb5b7b198dd286ad5e4cde2b89268dc94cf821f6e0fab05966d5b296'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.279/aviary_v1.0.279_linux_arm64.tar.gz'
      sha256 '0f453a5b5fb87647de258afe8052beda524549d1d4c494d30020e55bf9c717ff'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.279/aviary_v1.0.279_linux_amd64.tar.gz'
      sha256 '7219f61f7c5796c9e09709b2c8ef703748b9cc465194cba7c2bf4549374f083f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
