# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.236'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.236/aviary_v1.0.236_darwin_arm64.tar.gz'
      sha256 'd48655066365dbdbcbcf80356c50d175f25c30978d1225ae1d6312b6e85f8ef0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.236/aviary_v1.0.236_darwin_amd64.tar.gz'
      sha256 '2f615c7b7190ad33308b3a3bad1c22fffc66bdf62e713a8258268a9f00add81e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.236/aviary_v1.0.236_linux_arm64.tar.gz'
      sha256 '9b9f835726c545b35611283445573ad889662c0a4c7412df7027cd888c66dc88'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.236/aviary_v1.0.236_linux_amd64.tar.gz'
      sha256 'cb4f99bc5f52f11af768fa43f805a0e6b53369a297730ffefbf62e596f990bef'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
