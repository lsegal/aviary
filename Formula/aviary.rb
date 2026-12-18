# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.213'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.213/aviary_v1.0.213_darwin_arm64.tar.gz'
      sha256 '715366df7903ee68742672ccec19df6ef011c82734162f946cf386ba6d6021b5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.213/aviary_v1.0.213_darwin_amd64.tar.gz'
      sha256 '93af18c4698159138e5631ab3d141461c6c0535e42ef2a6de0abea9c5b0e8680'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.213/aviary_v1.0.213_linux_arm64.tar.gz'
      sha256 'f39f129586fcf1520ca3448dc37cbacd8b5e22c00466b1fb477c10c2ba5b41ee'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.213/aviary_v1.0.213_linux_amd64.tar.gz'
      sha256 '3a70e0f946f0cb2d2a8d0c90d63be4e1dd586ab98c7e14b7e6e8b56913d5943b'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
