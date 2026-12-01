# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.58'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.58/aviary_v1.0.58_darwin_arm64.tar.gz'
      sha256 '6335cf0dcdcda996ba9a99e63d1c50f7abc86b4e539ca6f285a59a5d8d1e067e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.58/aviary_v1.0.58_darwin_amd64.tar.gz'
      sha256 'cd139ddc5bd0122844075b5e859273e26481d653c42c60d16cb8bc17df9a1cd3'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.58/aviary_v1.0.58_linux_arm64.tar.gz'
      sha256 '292b32139c3d6e35e08792e11eeb44bf290ecac92d530fc37b657785c2e34eec'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.58/aviary_v1.0.58_linux_amd64.tar.gz'
      sha256 '5ae2422176499c2c10798227eca87b57f5470ae52a02888c29a51745cde7c84d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
