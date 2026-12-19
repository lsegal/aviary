# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.229'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.229/aviary_v1.0.229_darwin_arm64.tar.gz'
      sha256 'a3f4ee739994eb11034ca4b08aac12a3ff5456d7c41b0e664ff7bd3840cacf88'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.229/aviary_v1.0.229_darwin_amd64.tar.gz'
      sha256 '8645cf588f9203f0c605258312467bbbf920c129d16aff1dec8fd6c4357cf53f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.229/aviary_v1.0.229_linux_arm64.tar.gz'
      sha256 '3f5fda76db1f600d252c29e2418a73e6c38d39ebf365d7765e351261167dbf8b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.229/aviary_v1.0.229_linux_amd64.tar.gz'
      sha256 '321d9c73136fd0d216241d35b903aa64d0be79c1aa52029aa057f220121e3846'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
