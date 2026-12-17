# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.199'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.199/aviary_v1.0.199_darwin_arm64.tar.gz'
      sha256 'e14e4090d528737d7ceda5fb755d4ab429775e5166383cecc946be18c06d38be'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.199/aviary_v1.0.199_darwin_amd64.tar.gz'
      sha256 'b3f515525a911fa275a25559875e9bd6d0f2c808a8f7ae76a5523beac8f35d4d'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.199/aviary_v1.0.199_linux_arm64.tar.gz'
      sha256 '634dcec51037ddcb956890433945cb76a0c9c0057ffa452135961fc11a1411b2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.199/aviary_v1.0.199_linux_amd64.tar.gz'
      sha256 '5c27f2e615eaaf33e3a06ee7da5ef606d6a25a6581ca3add18a003a2d5127d5d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
