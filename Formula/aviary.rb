# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.79'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.79/aviary_v1.0.79_darwin_arm64.tar.gz'
      sha256 '763d943253ec467781fb54d22dfd2d9730f6de1e763121adbe8628cfc2667b4c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.79/aviary_v1.0.79_darwin_amd64.tar.gz'
      sha256 'b5d0641505a2cb9ad9b21f826f41e3a91cc156b54f9824f0c40355fd53fe164b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.79/aviary_v1.0.79_linux_arm64.tar.gz'
      sha256 'b17df53b7268e89b3b3da327c886863b7f16e99804ccae0d9c37d1f820c4378d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.79/aviary_v1.0.79_linux_amd64.tar.gz'
      sha256 'f8ee7e19cc246f945b924bdb1ac376e8e229b27cf2f1e586f548a42c0fa99bab'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
